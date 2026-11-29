package at.htlleonding.control;

import static org.junit.jupiter.api.Assertions.*;

import at.htlleonding.model.ConnectedDevice;
import org.junit.jupiter.api.Test;

class DeviceNameTest {
  @Test
  void customNameSurvivesTelemetryAndResetUsesLatestDetectedName() {
    var d = new ConnectedDevice();
    d.setHostname("Detected first");
    d.setCustomName("Nicos MacBook");
    d.setHostname("Detected after reconnect");
    assertEquals("Nicos MacBook", d.getHostname());
    assertEquals("Detected after reconnect", d.getDefaultHostname());
    d.setCustomName(null);
    assertEquals("Detected after reconnect", d.getHostname());
  }
}
