package at.htlleonding.mqtt;

import static io.restassured.RestAssured.given;
import static org.junit.jupiter.api.Assertions.*;

import at.htlleonding.boundary.TestRouters;
import at.htlleonding.model.RouterSettingsState;
import com.fasterxml.jackson.databind.*;
import com.fasterxml.jackson.databind.node.ObjectNode;
import io.quarkus.narayana.jta.QuarkusTransaction;
import io.quarkus.test.common.WithTestResource;
import io.quarkus.test.junit.QuarkusTest;
import io.quarkus.test.security.TestSecurity;
import io.restassured.http.ContentType;
import io.vertx.core.Vertx;
import io.vertx.mqtt.MqttClient;
import jakarta.inject.Inject;
import jakarta.persistence.EntityManager;
import java.time.Instant;
import java.util.concurrent.*;
import org.junit.jupiter.api.Test;

@QuarkusTest
@WithTestResource(
    value = MqttTelemetryTestResource.class,
    scope = io.quarkus.test.common.TestResourceScope.RESTRICTED_TO_CLASS)
class RouterSettingsControlIT {
  static final ObjectMapper JSON = new ObjectMapper();
  @Inject EntityManager em;

  @Test
  @TestSecurity(user = "settings-owner")
  void scopedSettingsAreTransientAndSecretsDoNotEnterDatabase() throws Exception {
    TestRouters.own(em, "settings-owner", 1L);
    given().get("/api/router-settings").then().statusCode(200);
    given()
        .contentType(ContentType.JSON)
        .body("{\"enabled\":true}")
        .put("/api/router-settings/adblock")
        .then()
        .statusCode(200)
        .body("adblock.desired", org.hamcrest.Matchers.equalTo(true));
    long deviceId =
        QuarkusTransaction.requiringNew()
            .call(
                () -> {
                  var d = new at.htlleonding.model.ConnectedDevice();
                  d.setRouter(em.find(at.htlleonding.model.Router.class, 1L));
                  d.setMacAddress("02:00:00:00:00:24");
                  d.setHostname("Detected-Mac");
                  d.setConnectionType("wifi");
                  em.persist(d);
                  em.flush();
                  return d.getId();
                });
    String namePath = "/api/device-management/" + deviceId + "/name";
    given()
        .contentType(ContentType.JSON)
        .body("{\"name\":\"Nicos MacBook\"}")
        .put(namePath)
        .then()
        .statusCode(200)
        .body("displayName", org.hamcrest.Matchers.equalTo("Nicos MacBook"));
    CountDownLatch loaded = new CountDownLatch(1), release = new CountDownLatch(1);
    CompletableFuture<Void> telemetry =
        CompletableFuture.runAsync(
            () ->
                QuarkusTransaction.requiringNew()
                    .run(
                        () -> {
                          var device =
                              em.find(at.htlleonding.model.ConnectedDevice.class, deviceId);
                          device.setHostname("Detected-concurrently");
                          loaded.countDown();
                          try {
                            if (!release.await(10, TimeUnit.SECONDS))
                              throw new IllegalStateException("test release missing");
                          } catch (InterruptedException e) {
                            Thread.currentThread().interrupt();
                            throw new IllegalStateException(e);
                          }
                        }));
    assertTrue(loaded.await(10, TimeUnit.SECONDS));
    try {
      given()
          .contentType(ContentType.JSON)
          .body("{\"name\":\"Concurrent alias\"}")
          .put(namePath)
          .then()
          .statusCode(200);
    } finally {
      release.countDown();
    }
    telemetry.get(10, TimeUnit.SECONDS);
    given()
        .get(namePath)
        .then()
        .statusCode(200)
        .body("displayName", org.hamcrest.Matchers.equalTo("Concurrent alias"))
        .body("defaultName", org.hamcrest.Matchers.equalTo("Detected-concurrently"));
    given()
        .contentType(ContentType.JSON)
        .body("{\"name\":\"Nicos MacBook\"}")
        .put(namePath)
        .then()
        .statusCode(200);
    QuarkusTransaction.requiringNew()
        .run(
            () ->
                em.find(at.htlleonding.model.ConnectedDevice.class, deviceId)
                    .setHostname("Detected-again"));
    given()
        .get(namePath)
        .then()
        .statusCode(200)
        .body("displayName", org.hamcrest.Matchers.equalTo("Nicos MacBook"));
    given()
        .delete(namePath)
        .then()
        .statusCode(200)
        .body("displayName", org.hamcrest.Matchers.equalTo("Detected-again"));
    given()
        .contentType(ContentType.JSON)
        .body("{\"name\":\"\"}")
        .put(namePath)
        .then()
        .statusCode(400);
    ObjectNode report =
        JSON.createObjectNode()
            .put("v", 1)
            .put("ts", Instant.now().getEpochSecond())
            .put("version", 0)
            .put("revision", "a".repeat(64))
            .put("state", "ready");
    report.putObject("values").put("routerName", "OpenWrt").put("mode", "GATEWAY");
    report.putObject("capabilities").put("routerName", true);
    MqttTelemetryTestResource.publish("nethera/1/telemetry/settings", report.toString());
    long until = System.nanoTime() + TimeUnit.SECONDS.toNanos(10);
    while (!given()
        .get("/api/router-settings")
        .then()
        .statusCode(200)
        .extract()
        .jsonPath()
        .getBoolean("fresh")) {
      if (System.nanoTime() > until) fail("settings report not ingested");
      Thread.sleep(50);
    }
    Vertx vertx = Vertx.vertx();
    MqttClient client = MqttClient.create(vertx);
    try {
      CompletableFuture<String> received = new CompletableFuture<>();
      client.publishHandler(message -> received.complete(message.payload().toString()));
      client
          .connect(
              MqttTelemetryTestResource.mosquitto.getMappedPort(1883),
              MqttTelemetryTestResource.mosquitto.getHost())
          .toCompletionStage()
          .toCompletableFuture()
          .get(10, TimeUnit.SECONDS);
      client
          .subscribe("nethera/1/config/settings", 1)
          .toCompletionStage()
          .toCompletableFuture()
          .get(10, TimeUnit.SECONDS);
      String body =
          "{\"action\":\"apply\",\"baseRevision\":\""
              + "a".repeat(64)
              + "\",\"changes\":{\"wifi\":[{\"section\":\"main\",\"password\":\"synthetic-secret-123\"}]}}";
      given()
          .contentType(ContentType.JSON)
          .body(body)
          .post("/api/router-settings")
          .then()
          .statusCode(200);
      JsonNode command = JSON.readTree(received.get(10, TimeUnit.SECONDS));
      assertEquals("apply", command.path("action").asText());
      assertEquals(
          "synthetic-secret-123",
          command.path("changes").path("wifi").get(0).path("password").asText());
      assertTrue(command.path("expiresAt").asLong() <= Instant.now().getEpochSecond() + 121);
      QuarkusTransaction.requiringNew()
          .run(
              () -> {
                RouterSettingsState state = em.find(RouterSettingsState.class, 1L);
                assertNotNull(state.requestId);
                assertFalse(state.report.contains("synthetic-secret"));
              });
      given()
          .contentType(ContentType.JSON)
          .body(body)
          .post("/api/router-settings")
          .then()
          .statusCode(409);
      var retained =
          MqttTelemetryTestResource.mosquitto.execInContainer(
              "mosquitto_sub",
              "-h",
              "localhost",
              "-t",
              "nethera/1/config/settings",
              "-C",
              "1",
              "-W",
              "1");
      assertNotEquals(0, retained.getExitCode());
      assertTrue(retained.getStdout().isEmpty(), "settings command was retained");
      report
          .put("version", command.path("version").asLong())
          .put("requestId", command.path("requestId").asText());
      MqttTelemetryTestResource.publish("nethera/1/telemetry/settings", report.toString());
      until = System.nanoTime() + TimeUnit.SECONDS.toNanos(10);
      while (given()
          .get("/api/router-settings")
          .then()
          .extract()
          .jsonPath()
          .getBoolean("waiting")) {
        if (System.nanoTime() > until) fail("acknowledgement missing");
        Thread.sleep(50);
      }
      CompletableFuture<String> removed = new CompletableFuture<>();
      client.publishHandler(message -> removed.complete(message.payload().toString()));
      given()
          .contentType(ContentType.JSON)
          .post("/api/device-management/" + deviceId + "/remove")
          .then()
          .statusCode(200);
      JsonNode forget = JSON.readTree(removed.get(10, TimeUnit.SECONDS));
      assertEquals("02:00:00:00:00:24", forget.path("changes").path("forgetDevice").asText());
      // Cached telemetry must not remove the entry before the router confirms.
      given().get(namePath).then().statusCode(200);
      report
          .put("version", forget.path("version").asLong())
          .put("requestId", forget.path("requestId").asText())
          .put("state", "deviceForgotten");
      MqttTelemetryTestResource.publish("nethera/1/telemetry/settings", report.toString());
      until = System.nanoTime() + TimeUnit.SECONDS.toNanos(10);
      while (given().get(namePath).statusCode() != 404) {
        if (System.nanoTime() > until) fail("router-confirmed removal missing");
        Thread.sleep(50);
      }
      report.putArray("reconnectedDevices").add("02:00:00:00:00:24");
      MqttTelemetryTestResource.publish("nethera/1/telemetry/settings", report.toString());
      until = System.nanoTime() + TimeUnit.SECONDS.toNanos(10);
      while (given().get(namePath).statusCode() != 200) {
        if (System.nanoTime() > until) fail("reconnection did not restore device");
        Thread.sleep(50);
      }

    } finally {
      client.disconnect();
      vertx.close();
    }
  }

  @Test
  @TestSecurity(user = "settings-other-owner")
  void anotherAccountCannotReadOrChangeTheRouter() {
    given().get("/api/router-settings").then().statusCode(404);
    given()
        .contentType(ContentType.JSON)
        .body("{}")
        .post("/api/router-settings")
        .then()
        .statusCode(404);
  }
}
