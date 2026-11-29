package at.htlleonding.model;

import jakarta.persistence.*;
import java.time.Instant;

@Entity
@Table(name = "router_settings_state")
public class RouterSettingsState {
  @Column(name = "forget_device_id")
  public Long forgetDeviceId;

  @Id
  @Column(name = "router_id")
  public Long routerId;

  @Column(name = "command_version")
  public Long commandVersion;

  @Column(name = "command_expires_at")
  public Instant commandExpiresAt;

  @Column(name = "request_id")
  public String requestId;

  @Column(name = "report", columnDefinition = "text")
  public String report;

  @Column(name = "reported_at")
  public Instant reportedAt;
}
