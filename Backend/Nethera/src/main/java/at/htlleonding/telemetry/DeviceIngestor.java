package at.htlleonding.telemetry;

import at.htlleonding.control.RouterControlChanged;
import at.htlleonding.model.ActivityLog;
import at.htlleonding.model.ConnectedDevice;
import at.htlleonding.model.Router;
import at.htlleonding.repository.ConnectedDevicesRepository;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.enterprise.event.Event;
import jakarta.inject.Inject;
import jakarta.persistence.EntityManager;
import jakarta.transaction.Transactional;

import java.time.LocalDateTime;
import java.util.HashSet;
import java.util.Set;

@ApplicationScoped
public class DeviceIngestor {

    static final String UNKNOWN_HOSTNAME = "Unbekannt";

    @Inject
    ConnectedDevicesRepository deviceRepository;

    @Inject
    EntityManager entityManager;

    @Inject
    Event<RouterControlChanged> controlChanged;

    @Transactional
    public void ingest(Router router, DeviceSnapshot snapshot) {
        router.recordContact(true);
        entityManager.merge(router);
        Set<String> leasedMacs = new HashSet<>();
        boolean devicesAdded = false;
        for (DeviceSnapshot.Lease lease : snapshot.leases()) {
            String mac = lease.mac().toLowerCase();
            leasedMacs.add(mac);
            String hostname = normalizeHostname(lease.hostname());
            boolean isOnline = snapshot.reachableMacs().contains(mac);
            ConnectedDevice existing = deviceRepository.findByMac(router, mac);
            // wifiMacs only lists stations associated right now. An offline phone still has a lease,
            // so keep its last known type instead of turning every disconnected WLAN device into LAN.
            String connectionType = snapshot.wifiMacs().contains(mac) ? "WIFI"
                    : isOnline || existing == null || existing.getConnectionType() == null ? "LAN"
                    : existing.getConnectionType();
            boolean wasNew = existing == null;
            devicesAdded |= wasNew;
            boolean wasOnline = existing != null && Boolean.TRUE.equals(existing.getOnline());

            ConnectedDevice device = deviceRepository.syncDevice(router, mac, lease.ip(), hostname, isOnline, connectionType);

            if (isOnline && !wasOnline) {
                emitActivityLog(router, device, "CONNECTED", hostname + " connected");
            } else if (!wasNew && wasOnline && !isOnline) {
                emitActivityLog(router, device, "DISCONNECTED", hostname + " disconnected");
            }
        }
        markMissingDevicesOffline(router, leasedMacs);
        // The publisher observes AFTER_SUCCESS, once for the whole snapshot.
        // Routine telemetry must not resend commands or invalidate existing acknowledgments.
        if (devicesAdded) controlChanged.fire(new RouterControlChanged());
    }

    // Devices whose lease vanished (router reboot clears /tmp/dhcp.leases, lease expired) would otherwise stay online forever.
    // An empty lease list is treated as unreliable (e.g. timed-out command) so one glitch can't disconnect everything.
    private void markMissingDevicesOffline(Router router, Set<String> leasedMacs) {
        if (leasedMacs.isEmpty()) {
            return;
        }
        for (ConnectedDevice device : deviceRepository.findOnline(router)) {
            if (!leasedMacs.contains(device.getMacAddress())) {
                device.setOnline(false);
                emitActivityLog(router, device, "DISCONNECTED", device.getHostname() + " disconnected");
            }
        }
    }

    private static String normalizeHostname(String hostname) {
        if (hostname == null || hostname.isBlank() || hostname.equals("*")) {
            return UNKNOWN_HOSTNAME;
        }
        return hostname;
    }

    private void emitActivityLog(Router router, ConnectedDevice device, String eventType, String details) {
        ActivityLog log = new ActivityLog();
        log.setDataSource(ActivityLog.DataSource.ROUTER);
        log.setEventType(eventType);
        log.setDetails(details);
        log.setTimestamp(LocalDateTime.now());
        log.setRouter(router);
        log.setDevice(device);
        entityManager.persist(log);
    }
}
