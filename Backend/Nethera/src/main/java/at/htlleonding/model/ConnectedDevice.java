package at.htlleonding.model;

import jakarta.persistence.*;
import java.time.LocalDateTime;
import java.util.Set;

@Entity
@org.hibernate.annotations.DynamicUpdate
 // Geändert von "connected_device" zu "device"
@Table(name = "device", uniqueConstraints = @UniqueConstraint(columnNames = {"router_id", "mac_address"}))
@NamedQuery(name = ConnectedDevice.QUERY_FIND_ALL, query = "SELECT d FROM ConnectedDevice d WHERE d.removedAt IS NULL")

public class ConnectedDevice extends TelemetryRecord {

    public final static String QUERY_FIND_ALL = "ConnectedDevice.findAll";

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "mac_address")
    private String macAddress;

    @Column(name = "ip_address")
    private String ipAddress;

    @Column(name = "hostname")
    private String hostname;

    @Column(name = "custom_name", length=80)
    private String customName;

    @Column(name="removed_at")
    private java.time.Instant removedAt;
    public java.time.Instant getRemovedAt(){return removedAt;}
    public void setRemovedAt(java.time.Instant value){removedAt=value;}

    @Column(name = "connection_type")
    private String connectionType;

    @Column(name = "last_seen")
    private LocalDateTime lastSeen;

    @Column(name = "is_online")
    private Boolean isOnline;

    @ManyToOne(fetch = FetchType.LAZY)
    @JoinColumn(name = "router_id")
    private Router router;

    @OneToMany(mappedBy = "device", cascade = CascadeType.ALL, orphanRemoval = true, fetch = FetchType.LAZY)
    private Set<ActivityLog> activityLogs;

    // Getter und Setter (füge getId/setId hinzu, falls nicht vorhanden)
    public Long getId() { return id; }
    public void setId(Long id) { this.id = id; }

    public String getMacAddress() {
        return macAddress;
    }

    public void setMacAddress(String macAddress) {
        this.macAddress = macAddress;
    }

    public String getIpAddress() {
        return ipAddress;
    }

    public void setIpAddress(String ipAddress) {
        this.ipAddress = ipAddress;
    }

    public String getHostname() {
        return customName == null ? hostname : customName;
    }

    public String getDefaultHostname() { return hostname; }
    public String getCustomName() { return customName; }
    public void setCustomName(String name) { customName = name; }

    public void setHostname(String hostname) {
        this.hostname = hostname;
    }

    public String getConnectionType() {
        return connectionType;
    }

    public void setConnectionType(String connectionType) {
        this.connectionType = connectionType;
    }

    public LocalDateTime getLastSeen() {
        return lastSeen;
    }

    public void setLastSeen(LocalDateTime lastSeen) {
        this.lastSeen = lastSeen;
    }

    public Router getRouter() {
        return router;
    }

    public void setRouter(Router router) {
        this.router = router;
    }

    public Boolean getOnline() { return isOnline; }
    public void setOnline(Boolean online) { isOnline = online; }

    public Set<ActivityLog> getActivityLogs() {
        return activityLogs;
    }

    public void setActivityLogs(Set<ActivityLog> activityLogs) {
        this.activityLogs = activityLogs;
    }
}
