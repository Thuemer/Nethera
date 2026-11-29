package at.htlleonding.control;

import at.htlleonding.model.*;
import at.htlleonding.telemetry.TelemetryConfig;
import at.htlleonding.telemetry.TelemetryMode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ObjectNode;
import io.netty.handler.codec.mqtt.MqttQoS;
import io.quarkus.narayana.jta.QuarkusTransaction;
import io.quarkus.runtime.StartupEvent;
import io.quarkus.runtime.ShutdownEvent;
import io.vertx.core.Vertx;
import io.smallrye.mutiny.Multi;
import io.smallrye.mutiny.operators.multi.processors.UnicastProcessor;
import io.smallrye.reactive.messaging.mqtt.MqttMessage;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.enterprise.event.*;
import jakarta.inject.Inject;
import jakarta.persistence.EntityManager;
import org.eclipse.microprofile.reactive.messaging.*;
import org.eclipse.microprofile.config.inject.ConfigProperty;
import org.jboss.logging.Logger;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.atomic.AtomicBoolean;

@ApplicationScoped
public class TimeControlPublisher {
    private static final ObjectMapper JSON = new ObjectMapper();
    private static final Logger LOG = Logger.getLogger(TimeControlPublisher.class);
    @Inject EntityManager em;
    @Inject TelemetryConfig config;
    @Inject ExecutorService executor;
    @Inject Vertx vertx;
    @ConfigProperty(name = "nethera.time-control.retry-millis", defaultValue = "60000")
    long retryMillis;
    private long retryTimer = -1;
    private final AtomicBoolean retryRunning = new AtomicBoolean();
    private final UnicastProcessor<Message<byte[]>> outgoing = UnicastProcessor.create();

    @Outgoing("router-time-config")
    Multi<Message<byte[]>> outgoing() { return outgoing; }
    public boolean enabled() { return config.mode() != TelemetryMode.SSH; }

    // legacy = Phase A daily rules (DeviceTimeLimit), schedules = Phase B model. Switched together
    // with the rebuilt frontend (tasks.md "Phase B delivery split").
    @ConfigProperty(name = "nethera.time.source", defaultValue = "legacy")
    String source;

    public boolean schedulesActive() {
        return "schedules".equalsIgnoreCase(source.trim());
    }

    public TimeDesiredState desired(long routerId) {
        if (schedulesActive()) {
            return fromSchedules(routerId);
        }
        return TimeDesiredState.build(routerId, em.createQuery(
                "SELECT l FROM DeviceTimeLimit l JOIN FETCH l.device d JOIN FETCH d.router WHERE d.router.id = :id", DeviceTimeLimit.class)
                .setParameter("id", routerId).getResultList());
    }

    private TimeDesiredState fromSchedules(long routerId) {
        Config config = em.createQuery("SELECT c FROM Config c WHERE c.routerId = :id", Config.class)
                .setParameter("id", routerId).getResultStream().findFirst().orElse(null);
        String timezone = config == null || config.getTimezone() == null ? Config.DEFAULT_TIMEZONE : config.getTimezone();
        String untilClockSync = config == null || config.getTimeLimitsUntilClockSync() == null
                ? Config.CLOCK_SYNC_OPEN : config.getTimeLimitsUntilClockSync();
        List<ConnectedDevice> devices = em.createQuery(
                "SELECT d FROM ConnectedDevice d JOIN FETCH d.router WHERE d.router.id = :id ORDER BY d.id", ConnectedDevice.class)
                .setParameter("id", routerId).getResultList();
        List<DeviceGroup> groups = em.createQuery("SELECT g FROM DeviceGroup g WHERE g.routerId = :id", DeviceGroup.class)
                .setParameter("id", routerId).getResultList();
        List<DeviceGroupMember> members = em.createQuery(
                "SELECT m FROM DeviceGroupMember m WHERE m.groupId IN (SELECT g.id FROM DeviceGroup g WHERE g.routerId = :id)", DeviceGroupMember.class)
                .setParameter("id", routerId).getResultList();
        List<Schedule> schedules = em.createNamedQuery(Schedule.QUERY_FIND_BY_ROUTER, Schedule.class)
                .setParameter("routerId", routerId).getResultList();
        List<ScheduleAssignment> assignments = em.createNamedQuery(ScheduleAssignment.QUERY_FIND_BY_ROUTER, ScheduleAssignment.class)
                .setParameter("routerId", routerId).getResultList();
        List<TimeOverride> overrides = em.createNamedQuery(TimeOverride.QUERY_FIND_BY_ROUTER, TimeOverride.class)
                .setParameter("routerId", routerId).getResultList();
        return TimeDesiredState.fromSchedules(routerId, timezone, untilClockSync, devices, groups, members,
                schedules, assignments, overrides, java.time.Instant.now());
    }

    public static String content(TimeDesiredState desired) {
        try { return JSON.writeValueAsString(desired); }
        catch (Exception e) { throw new IllegalStateException(e); }
    }

    // Prepare inside the save transaction, so a status read immediately after PUT
    // cannot confirm the previous version. No MQTT side effects before commit.
    public TimeControlState prepare(long routerId) {
        em.flush();
        String content = content(desired(routerId));
        TimeControlState state = em.find(TimeControlState.class, routerId);
        if (state == null) {
            state = new TimeControlState();
            state.routerId = routerId;
            em.persist(state);
        }
        if (!content.equals(state.desiredContent) || state.desiredVersion == null) {
            state.desiredVersion = Math.max(state.desiredVersion == null ? 1 : Math.addExact(state.desiredVersion, 1), System.currentTimeMillis());
            state.desiredContent = content;
        }
        return state;
    }

    void onStart(@Observes StartupEvent event) {
        if (!enabled()) return;
        requestRetry();
        // LeoCloud disables the general scheduler to prevent SSH polling.
        // Keep MQTT repair independent, with database work on a worker thread.
        retryTimer = vertx.setPeriodic(Math.max(1000, retryMillis), ignored -> requestRetry());
    }
    void onStop(@Observes ShutdownEvent event) {
        if (retryTimer >= 0) vertx.cancelTimer(retryTimer);
    }
    private void requestRetry() {
        if (!retryRunning.compareAndSet(false, true)) return;
        executor.execute(() -> {
            try { retry(); }
            finally { retryRunning.set(false); }
        });
    }
    void onChanged(@Observes(during = TransactionPhase.AFTER_SUCCESS) TimeControlChanged event) {
        executor.execute(() -> publish(event.routerId()));
    }

    // Bounded periodic retry also repairs broker retention loss. Only explicitly
    // configured routers have a state row; startup never activates legacy limits.
    void retry() {
        if (!enabled()) return;
        try {
            List<Long> ids = QuarkusTransaction.requiringNew().call(() -> {
                java.util.TreeSet<Long> routers = new java.util.TreeSet<>(
                        em.createQuery("SELECT s.routerId FROM TimeControlState s", Long.class).getResultList());
                if (schedulesActive()) {
                    // Schedules need no explicit activation; overrides also expire, which changes the content
                    routers.addAll(em.createQuery("SELECT DISTINCT s.routerId FROM Schedule s", Long.class).getResultList());
                    routers.addAll(em.createQuery("SELECT DISTINCT o.routerId FROM TimeOverride o", Long.class).getResultList());
                }
                return List.copyOf(routers);
            });
            ids.forEach(this::publish);
        } catch (Exception e) { LOG.warn("Time control retry: " + e.getMessage()); }
    }

    public synchronized void publish(long routerId) {
        if (!enabled()) return;
        try {
            byte[] payload = QuarkusTransaction.requiringNew().call(() -> {
                // Same per-router lock as writes, preventing concurrent versions.
                em.find(Router.class, routerId, jakarta.persistence.LockModeType.PESSIMISTIC_WRITE);
                TimeControlState state = prepare(routerId);
                ObjectNode message = (ObjectNode) JSON.readTree(state.desiredContent);
                message.put("v", 1);
                message.put("version", state.desiredVersion);
                return JSON.writeValueAsString(message).getBytes(StandardCharsets.UTF_8);
            });
            outgoing.onNext(MqttMessage.of("nethera/" + routerId + "/config/time", payload, MqttQoS.AT_LEAST_ONCE, true));
        } catch (Exception e) { LOG.warn("Time control publish: " + e.getMessage()); }
    }
}
