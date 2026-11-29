package at.htlleonding.model;

import jakarta.persistence.*;

// Assigns a schedule to a device or a device group. targetId points to device.id or
// device_group.id depending on targetType, so it has no foreign key; ownership is checked
// through CurrentRouter and dependent rows are deleted together with schedule or group.
@Entity
@Table(name = "schedule_assignment",
        uniqueConstraints = @UniqueConstraint(columnNames = {"schedule_id", "target_type", "target_id"}))
@NamedQuery(name = ScheduleAssignment.QUERY_FIND_ALL, query = "SELECT a FROM ScheduleAssignment a ORDER BY a.id")
@NamedQuery(name = ScheduleAssignment.QUERY_FIND_BY_ROUTER,
        query = "SELECT a FROM ScheduleAssignment a WHERE a.scheduleId IN (SELECT s.id FROM Schedule s WHERE s.routerId = :routerId) ORDER BY a.id")
@NamedQuery(name = ScheduleAssignment.QUERY_FIND_BY_SCHEDULE,
        query = "SELECT a FROM ScheduleAssignment a WHERE a.scheduleId = :scheduleId ORDER BY a.id")
@NamedQuery(name = ScheduleAssignment.QUERY_FIND_BY_TARGET,
        query = "SELECT a FROM ScheduleAssignment a WHERE a.targetType = :targetType AND a.targetId = :targetId ORDER BY a.id")
public class ScheduleAssignment {

    public static final String QUERY_FIND_ALL = "ScheduleAssignment.findAll";
    public static final String QUERY_FIND_BY_ROUTER = "ScheduleAssignment.findByRouter";
    public static final String QUERY_FIND_BY_SCHEDULE = "ScheduleAssignment.findBySchedule";
    public static final String QUERY_FIND_BY_TARGET = "ScheduleAssignment.findByTarget";

    public static final String TARGET_DEVICE = "DEVICE";
    public static final String TARGET_GROUP = "GROUP";
    public static final String STATUS_ACTIVE = "active";
    public static final String STATUS_PAUSED = "paused";

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "schedule_id", nullable = false)
    private Long scheduleId;

    // DEVICE or GROUP
    @Column(name = "target_type", nullable = false)
    private String targetType;

    @Column(name = "target_id", nullable = false)
    private Long targetId;

    // active or paused
    @Column(nullable = false)
    private String status = STATUS_ACTIVE;

    public Long getId() {
        return id;
    }

    public void setId(Long id) {
        this.id = id;
    }

    public Long getScheduleId() {
        return scheduleId;
    }

    public void setScheduleId(Long scheduleId) {
        this.scheduleId = scheduleId;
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

    public String getStatus() {
        return status;
    }

    public void setStatus(String status) {
        this.status = status;
    }
}
