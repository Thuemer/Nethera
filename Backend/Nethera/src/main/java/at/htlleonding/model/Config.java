package at.htlleonding.model;

import jakarta.persistence.*;
import org.hibernate.annotations.ColumnDefault;

@Entity
@Table(name = "config")
@NamedQuery(name = Config.QUERY_FIND_ALL, query = "SELECT c FROM Config c")
public class Config implements RouterScoped {

    public static final String QUERY_FIND_ALL = "Config.findAll";

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "router_id", unique = true)
    private Long routerId;

    @Column(name = "router_name")
    private String routerName;

    @Column(name = "mode")
    private String mode;

    @Column(name = "updates")
    private Boolean updates;

    @Column(name = "dns_blocking")
    private Boolean dnsBlocking;

    @Column(name = "lan_ip")
    private String lanIp;

    @Column(name = "gateway_ip")
    private String gatewayIp;

    @Column(name = "guest_network")
    private Boolean guestNetwork;

    @Column(name = "profiling")
    private Boolean profiling;

    public static final String DEFAULT_TIMEZONE = "Europe/Vienna";
    public static final String CLOCK_SYNC_OPEN = "OPEN";
    public static final String CLOCK_SYNC_BLOCK = "BLOCK";

    // IANA time zone of the router; schedule windows are local wall-clock times in it
    @ColumnDefault("'" + DEFAULT_TIMEZONE + "'")
    @Column(name = "timezone", nullable = false)
    private String timezone;

    // What the router does with time rules while its clock is not synchronised after a boot:
    // OPEN = no time rules until synced, BLOCK = block devices that have a schedule
    @ColumnDefault("'" + CLOCK_SYNC_OPEN + "'")
    @Column(name = "time_limits_until_clock_sync", nullable = false)
    private String timeLimitsUntilClockSync;

    // Defaults here and not as field initialisers: ConfigsResource reads the request body into a
    // Config, and an initialiser would turn "not sent" into "reset to default"
    @PrePersist
    void timeDefaults() {
        if (timezone == null) {
            timezone = DEFAULT_TIMEZONE;
        }
        if (timeLimitsUntilClockSync == null) {
            timeLimitsUntilClockSync = CLOCK_SYNC_OPEN;
        }
    }

    public Long getId() {
        return id;
    }

    public void setId(Long id) {
        this.id = id;
    }

    public String getRouterName() {
        return routerName;
    }

    public void setRouterName(String routerName) {
        this.routerName = routerName;
    }

    public String getMode() {
        return mode;
    }

    public void setMode(String mode) {
        this.mode = mode;
    }

    public Boolean getUpdates() {
        return updates;
    }

    public void setUpdates(Boolean updates) {
        this.updates = updates;
    }

    public Boolean getDnsBlocking() {
        return dnsBlocking;
    }

    public void setDnsBlocking(Boolean dnsBlocking) {
        this.dnsBlocking = dnsBlocking;
    }

    public String getLanIp() {
        return lanIp;
    }

    public void setLanIp(String lanIp) {
        this.lanIp = lanIp;
    }

    public String getGatewayIp() {
        return gatewayIp;
    }

    public void setGatewayIp(String gatewayIp) {
        this.gatewayIp = gatewayIp;
    }

    public Boolean getGuestNetwork() {
        return guestNetwork;
    }

    public void setGuestNetwork(Boolean guestNetwork) {
        this.guestNetwork = guestNetwork;
    }

    public Boolean getProfiling() {
        return profiling;
    }

    public void setProfiling(Boolean profiling) {
        this.profiling = profiling;
    }

    public Long getRouterId() {
        return routerId;
    }

    public void setRouterId(Long routerId) {
        this.routerId = routerId;
    }

    public String getTimezone() {
        return timezone;
    }

    public void setTimezone(String timezone) {
        this.timezone = timezone;
    }

    public String getTimeLimitsUntilClockSync() {
        return timeLimitsUntilClockSync;
    }

    public void setTimeLimitsUntilClockSync(String timeLimitsUntilClockSync) {
        this.timeLimitsUntilClockSync = timeLimitsUntilClockSync;
    }
}
