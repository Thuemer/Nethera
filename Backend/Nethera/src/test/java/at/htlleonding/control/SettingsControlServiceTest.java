package at.htlleonding.control;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.Mockito.*;

import at.htlleonding.model.RouterSettingsState;
import com.fasterxml.jackson.databind.*;
import jakarta.persistence.EntityManager;
import jakarta.persistence.Query;
import jakarta.enterprise.event.Event;
import jakarta.ws.rs.BadRequestException;
import java.time.Instant;
import org.junit.jupiter.api.*;

class SettingsControlServiceTest {
  static final ObjectMapper JSON = new ObjectMapper();

  @Test
  void restoredDevicesReconcileOnceButRepeatedReportsDoNot() {
    var service = new SettingsControlService();
    service.em = mock(EntityManager.class);
    service.rulesChanged = mock(Event.class);
    var state = new RouterSettingsState();
    state.routerId = 1L;
    when(service.em.find(RouterSettingsState.class, 1L)).thenReturn(state);
    Query query = mock(Query.class);
    when(service.em.createQuery(contains("d.removedAt IS NOT NULL"))).thenReturn(query);
    when(query.setParameter(anyString(), any())).thenReturn(query);
    when(query.executeUpdate()).thenReturn(1, 1, 0, 0);
    var report = JSON.createObjectNode().put("v", 1).put("ts", Instant.now().getEpochSecond())
        .put("version", 7).put("revision", "a".repeat(64)).put("state", "ready");
    report.putObject("values").put("routerName", "OpenWrt");
    report.putObject("capabilities");
    report.putArray("reconnectedDevices").add("02:27:00:00:00:27").add("02:27:00:00:00:28");

    service.ingest(1, report.toString());
    verify(service.rulesChanged).fire(any(RouterControlChanged.class));
    service.ingest(1, report.toString());
    verifyNoMoreInteractions(service.rulesChanged);
    verify(query, times(4)).setParameter("router", 1L);
  }

  @Test
  void validatesNestedCredentialsAndRejectsUnknownFields() throws Exception {
    for (String payload :
        new String[] {
          "{\"routerName\":\"Nethera\",\"updates\":true}",
          "{\"wifi\":[{\"section\":\"main\",\"password\":\"safe'password\"}]}",
          "{\"gatewayIp\":\"\"}",
          "{\"wifi\":[{\"section\":\"main\",\"hidden\":true}]}"
        }) assertDoesNotThrow(() -> SettingsControlService.validateChanges(JSON.readTree(payload)));
    for (String payload :
        new String[] {
          "{\"routerName\":\"router;reboot\"}",
          "{\"updates\":\"true\"}",
          "{\"wifi\":[{\"section\":\"main\",\"hidden\":\"true\"}]}",
          "{\"guestPassword\":\"weak\"}",
          "{\"other\":true}",
          "{\"wifi\":[{\"section\":\"main\",\"key\":\"password\"}]}",
          "{\"lanIp\":\"1.2.3.999\"}"
        })
      assertThrows(
          BadRequestException.class,
          () -> SettingsControlService.validateChanges(JSON.readTree(payload)),
          payload);
  }

  @Test
  void readbackProjectionNeverPersistsPasswordsAndRejectsOutdatedReports() throws Exception {
    var service = new SettingsControlService();
    service.em = mock(EntityManager.class);
    var state = new RouterSettingsState();
    state.routerId = 1L;
    when(service.em.find(RouterSettingsState.class, 1L)).thenReturn(state);
    var report =
        JSON.createObjectNode()
            .put("v", 1)
            .put("ts", Instant.now().getEpochSecond())
            .put("version", 7)
            .put("revision", "a".repeat(64))
            .put("state", "ready");
    report.putObject("capabilities").put("routerName", true);
    var values =
        report
            .putObject("values")
            .put("routerName", "Nethera")
            .put("model", "Test router")
            .put("wanUp", false)
            .put("password", "secret-main")
            .put("guestPassword", "secret-guest");
    values
        .putArray("wifi")
        .addObject()
        .put("section", "main")
        .put("ssid", "Home")
        .put("hidden", true)
        .put("key", "secret-key");
    service.ingest(1, report.toString());
    assertNotNull(state.report);
    assertFalse(state.report.contains("secret"));
    assertEquals("Test router", JSON.readTree(state.report).path("values").path("model").asText());
    assertTrue(
        JSON.readTree(state.report).path("values").path("wifi").get(0).path("hidden").asBoolean());
    assertEquals(
        "Home",
        JSON.readTree(state.report).path("values").path("wifi").get(0).path("ssid").asText());
    String accepted = state.report;
    report.put("version", 6);
    service.ingest(1, report.toString());
    assertEquals(accepted, state.report);
    report.put("version", 8).put("ts", Instant.now().plusSeconds(100).getEpochSecond());
    service.ingest(1, report.toString());
    assertEquals(accepted, state.report);
  }
}
