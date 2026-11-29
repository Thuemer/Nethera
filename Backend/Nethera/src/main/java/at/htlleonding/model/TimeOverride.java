package at.htlleonding.model;

import jakarta.persistence.*;

import java.time.Instant;

// Instant action for a device or group: "Jetzt offline" (BLOCK) or "Jetzt freigeben" (ALLOW).
// One override per target; a new one replaces the old. untilTs null = until switched off.
@Entity
@Table(name = "time_override", uniqueConstraints = @UniqueConstraint(columnNames = {"target_type", "target_id"}))
@NamedQuery(name = TimeOverride.QUERY_FIND_ALL, query = "SELECT o FROM TimeOverride o ORDER BY o.id")
@NamedQuery(name = TimeOverride.QUERY_FIND_BY_ROUTER, query = "SELECT o FROM TimeOverride o WHERE o.routerId = :routerId ORDER BY o.id")
@NamedQuery(name = TimeOverride.QUERY_FIND_BY_TARGET,
        query = "SELECT o FROM TimeOverride o WHERE o.targetType = :targetType AND o.targetId = :targetId")
public class TimeOverride implements RouterScoped {

    public static final String QUERY_FIND_ALL = "TimeOverride.findAll";
    public static final String QUERY_FIND_BY_ROUTER = "TimeOverride.findByRouter";
    public static final String QUERY_FIND_BY_TARGET = "TimeOverride.findByTarget";

    public static final String MODE_BLOCK = "BLOCK";
    public static final String MODE_ALLOW = "ALLOW";

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "router_id", nullable = false)
    private Long routerId;

    // DEVICE or GROUP (same values as ScheduleAssignment)
    @Column(name = "target_type", nullable = false)
    private String targetType;

    @Column(name = "target_id", nullable = false)
    private Long targetId;

    // BLOCK or ALLOW
    @Column(nullable = false)
    private String mode;

    @Column(name = "until_ts")
    private Instant untilTs;

    public Long getId() {
        return id;
    }

    public void setId(Long id) {
        this.id = id;
    }

    @Override
    public Long getRouterId() {
        return routerId;
    }

    public void setRouterId(Long routerId) {
        this.routerId = routerId;
    }

    public String getTargetType() {
        return targetType;
    }

    public void setTargetType(String targetType) {
        this.targetType = targetType;
    }

    public Long getTargetId() {
        return targetId;
    }

    public void setTargetId(Long targetId) {
        this.targetId = targetId;
    }

    public String getMode() {
        return mode;
    }

    public void setMode(String mode) {
        this.mode = mode;
    }

    public Instant getUntilTs() {
        return untilTs;
    }

    public void setUntilTs(Instant untilTs) {
        this.untilTs = untilTs;
    }

    // Expired overrides are kept until replaced or removed, but have no effect
    public boolean activeAt(Instant now) {
        return untilTs == null || untilTs.isAfter(now);
    }
}
