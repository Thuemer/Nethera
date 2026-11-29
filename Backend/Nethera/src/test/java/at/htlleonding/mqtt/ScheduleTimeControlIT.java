package at.htlleonding.mqtt;

import at.htlleonding.boundary.TestRouters;
import at.htlleonding.model.*;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import io.quarkus.narayana.jta.QuarkusTransaction;
import io.quarkus.test.common.WithTestResource;
import io.quarkus.test.junit.QuarkusTest;
import io.quarkus.test.junit.QuarkusTestProfile;
import io.quarkus.test.junit.TestProfile;
import io.quarkus.test.security.TestSecurity;
import io.restassured.http.ContentType;
import jakarta.inject.Inject;
import jakarta.persistence.EntityManager;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.Map;
import java.util.concurrent.Callable;

import static at.htlleonding.mqtt.MqttTelemetryTestResource.publish;
import static io.restassured.RestAssured.given;
import static org.hamcrest.Matchers.*;
import static org.junit.jupiter.api.Assertions.*;

// Phase B1 (device-time-limits task 4.4): schedule API, ownership, validation, cascades,
// published config/time content and router-control status with nethera.time.source=schedules
@QuarkusTest
@TestProfile(ScheduleTimeControlIT.SchedulesSource.class)
@WithTestResource(MqttTelemetryTestResource.class)
class ScheduleTimeControlIT {

    public static class SchedulesSource implements QuarkusTestProfile {
        @Override
        public Map<String, String> getConfigOverrides() {
            return Map.of("nethera.time.source", "schedules");
        }
    }

    static final ObjectMapper JSON = new ObjectMapper();
    static final String MAC = "02:27:00:00:00:41";
    static final String NIGHT = "{\"name\":\"Nachtruhe Test\",\"windows\":[{\"weekdays\":[\"MO\",\"TU\",\"WE\",\"TH\",\"FR\"],"
            + "\"from\":\"21:00\",\"until\":\"07:00\"}],\"budgets\":[{\"weekdays\":[\"SA\",\"SU\"],\"minutes\":240}]}";

    @Inject
    EntityManager em;

    @Test
    @TestSecurity(user = "schedule-owner")
    void scheduleApiPublishesAndConfirms() throws Exception {
        TestRouters.own(em, "schedule-owner", 1L);
        long[] ids = QuarkusTransaction.requiringNew().call(() -> {
            ConnectedDevice device = device(em.find(Router.class, 1L), MAC);
            em.persist(device);
            Router other = new Router();
            other.setName("Fremder Router");
            em.persist(other);
            ConnectedDevice foreignDevice = device(other, "02:27:00:00:00:42");
            em.persist(foreignDevice);
            DeviceGroup foreignGroup = new DeviceGroup();
            foreignGroup.setRouterId(other.getId());
            foreignGroup.setName("Fremde Gruppe");
            em.persist(foreignGroup);
            Schedule foreignSchedule = new Schedule();
            foreignSchedule.setRouterId(other.getId());
            foreignSchedule.setName("Fremd");
            foreignSchedule.setWindows(java.util.List.of(new ScheduleWindow("MO", "10:00", "11:00")));
            em.persist(foreignSchedule);
            em.flush();
            return new long[] {device.getId(), foreignDevice.getId(), foreignGroup.getId(), foreignSchedule.getId()};
        });
        long deviceId = ids[0], foreignDeviceId = ids[1], foreignGroupId = ids[2], foreignScheduleId = ids[3];

        // --- create schedule and group, assign through the group ---
        long scheduleId = given().contentType(ContentType.JSON).body(NIGHT).post("/api/schedules")
                .then().statusCode(201)
                .body("windows[0].weekdays", contains("MO", "TU", "WE", "TH", "FR"))
                .body("budgets[0].minutes", equalTo(240))
                .extract().jsonPath().getLong("id");
        long groupId = given().contentType(ContentType.JSON).body("{\"name\":\"Kinder Test\"}").post("/api/security/groups")
                .then().statusCode(200).extract().jsonPath().getLong("id");
        given().contentType(ContentType.JSON).put("/api/security/groups/" + groupId + "/members/" + deviceId).then().statusCode(200);
        long assignmentId = given().contentType(ContentType.JSON)
                .body("{\"scheduleId\":" + scheduleId + ",\"targetType\":\"GROUP\",\"targetId\":" + groupId + "}")
                .post("/api/schedule-assignments").then().statusCode(201).body("status", equalTo("active"))
                .extract().jsonPath().getLong("id");

        JsonNode desired = await(() -> {
            JsonNode config = retained();
            return config != null && config.path("devices").has(MAC) ? config : null;
        });
        JsonNode rule = desired.path("devices").path(MAC);
        assertEquals("Europe/Vienna", desired.path("timezone").asText());
        assertEquals("OPEN", desired.path("untilClockSync").asText());
        assertEquals("21:00", rule.path("windows").get(0).path("from").asText());
        assertEquals(240, rule.path("budgets").path("SA").asInt());
        assertTrue(rule.path("block").isMissingNode());
        long version = desired.path("version").asLong();

        // --- ownership: foreign IDs are 404 and store nothing ---
        assign(scheduleId, "GROUP", foreignGroupId).then().statusCode(404);
        assign(scheduleId, "DEVICE", foreignDeviceId).then().statusCode(404);
        assign(foreignScheduleId, "DEVICE", deviceId).then().statusCode(404);
        given().contentType(ContentType.JSON).body(NIGHT).put("/api/schedules/" + foreignScheduleId).then().statusCode(404);
        given().delete("/api/schedules/" + foreignScheduleId).then().statusCode(404);
        given().contentType(ContentType.JSON).body("{\"mode\":\"BLOCK\",\"until\":null}")
                .put("/api/time-overrides/GROUP/" + foreignGroupId).then().statusCode(404);
        given().get("/api/schedules").then().statusCode(200).body("id", not(hasItem((int) foreignScheduleId)));

        // --- validation: 400 and nothing stored ---
        for (String invalid : new String[] {
                NIGHT.replace("\"07:00\"", "\"21:00\""),                                    // from == until
                NIGHT.replace("\"21:00\"", "\"25:00\""),                                    // not HH:mm
                NIGHT.replace("\"MO\",", "\"XX\","),                                        // unknown weekday
                NIGHT.replace("[\"MO\",\"TU\",\"WE\",\"TH\",\"FR\"]", "[]"),                // window without weekday
                NIGHT.replace("240", "1441"),                                               // budget too large
                NIGHT.replace("Nachtruhe Test", " "),                                       // blank name
                NIGHT.replace("Nachtruhe Test", "x".repeat(61)),                            // name too long
                "{\"name\":\"Leer\",\"windows\":[],\"budgets\":[]}",                         // nothing to enforce
                "{\"name\":\"Doppelt\",\"budgets\":[{\"weekdays\":[\"MO\"],\"minutes\":60},"
                        + "{\"weekdays\":[\"MO\",\"TU\"],\"minutes\":90}]}",                // weekday in two budgets
                "{\"name\":\"Viele\",\"windows\":[" + "{\"weekdays\":[\"MO\"],\"from\":\"01:00\",\"until\":\"02:00\"},".repeat(20)
                        + "{\"weekdays\":[\"MO\"],\"from\":\"03:00\",\"until\":\"04:00\"}]}"  // 21 windows
        }) {
            given().contentType(ContentType.JSON).body(invalid).post("/api/schedules").then().statusCode(400);
        }
        given().get("/api/schedules").then().body("name", hasItem("Nachtruhe Test")).body("name", not(hasItem("Doppelt")));
        assign(scheduleId, "ROUTER", deviceId).then().statusCode(400);
        given().contentType(ContentType.JSON).body("{\"status\":\"sleeping\"}")
                .put("/api/schedule-assignments/" + assignmentId).then().statusCode(400);
        given().contentType(ContentType.JSON).body("{\"mode\":\"BLOCK\",\"until\":\"2020-01-01T00:00:00Z\"}")
                .put("/api/time-overrides/DEVICE/" + deviceId).then().statusCode(400);
        given().contentType(ContentType.JSON).body("{\"mode\":\"OFF\",\"until\":null}")
                .put("/api/time-overrides/DEVICE/" + deviceId).then().statusCode(400);
        long configId = given().get("/api/configs/list").then().statusCode(200).extract().jsonPath().getLong("[0].id");
        given().contentType(ContentType.JSON).body("{\"timezone\":\"Mars/Olympus\"}")
                .put("/api/configs/" + configId).then().statusCode(400);
        given().contentType(ContentType.JSON).body("{\"timeLimitsUntilClockSync\":\"MAYBE\"}")
                .put("/api/configs/" + configId).then().statusCode(400);
        assertEquals(version, retained().path("version").asLong(), "Rejected requests must not publish");

        // --- duplicate assignment is 409, identical schedule save keeps the version ---
        assign(scheduleId, "GROUP", groupId).then().statusCode(409);
        given().contentType(ContentType.JSON).body(NIGHT).put("/api/schedules/" + scheduleId).then().statusCode(200);
        assertEquals(version, await(ScheduleTimeControlIT::retained).path("version").asLong());

        // --- status: confirmed, pending, offline ---
        String path = "timeLimits.'" + deviceId + "'";
        publish("nethera/1/status", "online");
        await(() -> "online".equals(status().path("connection").asText()) ? true : null);
        publish("nethera/1/telemetry/time", report(version, true));
        await(() -> status().path("timeLimits").path(Long.toString(deviceId)).path("applied").asBoolean() ? true : null);
        given().get("/api/router-control/status").then()
                .body("timeApplied", equalTo(true))
                .body(path + ".blockedNow", equalTo(true))
                .body(path + ".reason", equalTo("window"))
                .body("timezone", equalTo("Europe/Vienna"));

        // Router time settings change the content: new version, timezone in the message, pending again
        given().contentType(ContentType.JSON).body("{\"timezone\":\"Europe/Berlin\",\"timeLimitsUntilClockSync\":\"BLOCK\"}")
                .put("/api/configs/" + configId).then().statusCode(200)
                .body("timezone", equalTo("Europe/Berlin")).body("timeLimitsUntilClockSync", equalTo("BLOCK"));
        JsonNode berlin = await(() -> {
            JsonNode config = retained();
            return config.path("version").asLong() > version ? config : null;
        });
        assertEquals("Europe/Berlin", berlin.path("timezone").asText());
        assertEquals("BLOCK", berlin.path("untilClockSync").asText());
        given().get("/api/router-control/status").then().body(path + ".applied", equalTo(false))
                .body(path + ".blockedNow", nullValue());
        // A client that does not know the new fields keeps them
        given().contentType(ContentType.JSON).body("{\"routerName\":\"Nethera Router\"}")
                .put("/api/configs/" + configId).then().statusCode(200).body("timezone", equalTo("Europe/Berlin"));

        long berlinVersion = berlin.path("version").asLong();
        publish("nethera/1/telemetry/time", report(berlinVersion, true));
        await(() -> status().path("timeLimits").path(Long.toString(deviceId)).path("applied").asBoolean() ? true : null);
        publish("nethera/1/status", "offline");
        await(() -> "offline".equals(status().path("connection").asText()) ? true : null);
        given().get("/api/router-control/status").then().body(path + ".applied", equalTo(false));
        publish("nethera/1/status", "online");
        await(() -> "online".equals(status().path("connection").asText()) ? true : null);

        // --- instant action on the device, replaced by a second PUT ---
        given().contentType(ContentType.JSON).body("{\"mode\":\"ALLOW\",\"until\":null}")
                .put("/api/time-overrides/DEVICE/" + deviceId).then().statusCode(200).body("mode", equalTo("ALLOW"));
        String until = Instant.now().plusSeconds(3600).toString();
        given().contentType(ContentType.JSON).body("{\"mode\":\"BLOCK\",\"until\":\"" + until + "\"}")
                .put("/api/time-overrides/dEvIcE/" + deviceId).then().statusCode(200).body("mode", equalTo("BLOCK"));
        JsonNode blocked = await(() -> {
            JsonNode config = retained();
            return config.path("devices").path(MAC).has("block") ? config : null;
        });
        assertEquals(Instant.parse(until).getEpochSecond(), blocked.path("devices").path(MAC).path("block").path("until").asLong());
        assertTrue(blocked.path("devices").path(MAC).path("allow").isMissingNode(), "PUT replaces the override");
        given().get("/api/time-overrides").then().body("size()", equalTo(1));

        // --- cascades: deleting the group removes its assignment, deleting the schedule its assignments ---
        long secondSchedule = given().contentType(ContentType.JSON).body(NIGHT.replace("Nachtruhe Test", "Lernzeit Test"))
                .post("/api/schedules").then().statusCode(201).extract().jsonPath().getLong("id");
        assign(secondSchedule, "DEVICE", deviceId).then().statusCode(201);
        given().contentType(ContentType.JSON).body("{\"mode\":\"BLOCK\",\"until\":null}")
                .put("/api/time-overrides/GROUP/" + groupId).then().statusCode(200);
        given().delete("/api/security/groups/" + groupId).then().statusCode(204);
        assertEquals(0L, count("SELECT COUNT(a) FROM ScheduleAssignment a WHERE a.targetType = 'GROUP' AND a.targetId = " + groupId));
        assertEquals(0L, count("SELECT COUNT(o) FROM TimeOverride o WHERE o.targetType = 'GROUP' AND o.targetId = " + groupId));
        given().delete("/api/schedules/" + secondSchedule).then().statusCode(204);
        assertEquals(0L, count("SELECT COUNT(a) FROM ScheduleAssignment a WHERE a.scheduleId = " + secondSchedule));
        given().delete("/api/time-overrides/DEVICE/" + deviceId).then().statusCode(204);
        given().delete("/api/time-overrides/DEVICE/" + deviceId).then().statusCode(404);

        // Nothing left for the device: the published state no longer contains it
        JsonNode cleared = await(() -> {
            JsonNode config = retained();
            return config != null && !config.path("devices").has(MAC) ? config : null;
        });
        assertTrue(cleared.path("version").asLong() > blocked.path("version").asLong());
        given().delete("/api/schedules/" + scheduleId).then().statusCode(204);
    }

    private static ConnectedDevice device(Router router, String mac) {
        ConnectedDevice device = new ConnectedDevice();
        device.setRouter(router);
        device.setMacAddress(mac);
        device.setHostname("Schedule test " + mac);
        device.setDataSource(TelemetryRecord.DataSource.ROUTER);
        return device;
    }

    private static io.restassured.response.Response assign(long scheduleId, String type, long targetId) {
        return given().contentType(ContentType.JSON)
                .body("{\"scheduleId\":" + scheduleId + ",\"targetType\":\"" + type + "\",\"targetId\":" + targetId + "}")
                .post("/api/schedule-assignments");
    }

    private long count(String jpql) {
        return QuarkusTransaction.requiringNew().call(() -> em.createQuery(jpql, Long.class).getSingleResult());
    }

    private static String report(long version, boolean device) {
        var root = JSON.createObjectNode().put("v", 1).put("ts", Instant.now().getEpochSecond()).put("version", version)
                .put("applied", true).put("clockSynced", true);
        var devices = root.putObject("devices");
        if (device) {
            devices.putObject(MAC).put("usedMinutes", 5).put("budgetMinutes", 240).put("blocked", true).put("reason", "window");
        }
        return root.toString();
    }

    private static JsonNode status() throws Exception {
        return JSON.readTree(given().get("/api/router-control/status").then().statusCode(200).extract().asString());
    }

    private static JsonNode retained() throws Exception {
        var result = MqttTelemetryTestResource.mosquitto.execInContainer("mosquitto_sub", "-h", "localhost",
                "-t", "nethera/1/config/time", "-C", "1", "-W", "2");
        return result.getStdout().isBlank() ? null : JSON.readTree(result.getStdout());
    }

    private static <T> T await(Callable<T> probe) throws Exception {
        Instant deadline = Instant.now().plusSeconds(20);
        while (Instant.now().isBefore(deadline)) {
            T value = probe.call();
            if (value != null) {
                return value;
            }
            Thread.sleep(100);
        }
        throw new AssertionError("No expected router state within 20 seconds");
    }
}
