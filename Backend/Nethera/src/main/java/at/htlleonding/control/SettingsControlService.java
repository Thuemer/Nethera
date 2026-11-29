package at.htlleonding.control;

import at.htlleonding.model.*;
import com.fasterxml.jackson.databind.*;
import com.fasterxml.jackson.databind.node.*;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.enterprise.event.Event;
import jakarta.inject.Inject;
import jakarta.persistence.*;
import jakarta.ws.rs.*;
import java.time.Instant;
import java.util.*;

@ApplicationScoped
public class SettingsControlService {
  private static final ObjectMapper JSON = new ObjectMapper();
  private static final Set<String> CHANGES =
      Set.of(
          "routerName",
          "mode",
          "updates",
          "lanIp",
          "gatewayIp",
          "guestNetwork",
          "guestSsid",
          "guestPassword",
          "profiling",
          "uplinkSsid",
          "uplinkPassword",
          "uplinkRadio",
          "wifi",
          "forgetDevice");
  private static final Set<String> BOOLS = Set.of("updates", "guestNetwork", "profiling");
  private static final Set<String> VALUES =
      Set.of(
          "routerName",
          "mode",
          "updates",
          "lanIp",
          "netmask",
          "gatewayIp",
          "gatewayOverride",
          "guestNetwork",
          "guestSsid",
          "guestIp",
          "profiling",
          "uplinkSsid",
          "uplinkRadio",
          "firmware",
          "model",
          "kernel",
          "wanIp",
          "wanProtocol",
          "wanUp",
          "dhcpEnabled",
          "dhcpLease",
          "timezone",
          "dnsBlocking");
  @Inject EntityManager em;
  @Inject SettingsControlPublisher publisher;
  @Inject Event<SettingsCommandReady> commands;
  @Inject Event<RouterControlChanged> rulesChanged;
  @Inject Event<TimeControlChanged> timeChanged;

  public ObjectNode status(long routerId) {
    RouterSettingsState state = em.find(RouterSettingsState.class, routerId);
    ObjectNode view = JSON.createObjectNode();
    Config config =
        em.createQuery("SELECT c FROM Config c WHERE c.routerId = :id", Config.class)
            .setParameter("id", routerId)
            .getResultStream()
            .findFirst()
            .orElse(null);
    RouterControlState dns = em.find(RouterControlState.class, routerId);
    if (config != null) {
      ObjectNode adblock = view.putObject("adblock");
      adblock.put("desired", Boolean.TRUE.equals(config.getDnsBlocking()));
      adblock.put(
          "confirmed",
          dns != null
              && dns.versionConfirmed()
              && Objects.equals(config.getDnsBlocking(), dns.getAdblockEnabled()));
    }
    view.put("available", state != null && state.report != null);
    if (state == null || state.report == null) {
      view.put("fresh", false);
      return view;
    }
    try {
      view.set("report", JSON.readTree(state.report));
    } catch (Exception e) {
      throw new IllegalStateException("Invalid saved router settings state");
    }
    boolean fresh =
        state.reportedAt != null
            && state.reportedAt.isAfter(Instant.now().minusSeconds(45))
            && state.reportedAt.isBefore(Instant.now().plusSeconds(30));
    view.put("fresh", fresh);
    view.put(
        "writable",
        fresh
            && publisher.enabled()
            && !view.path("report").path("state").asText().equals("error"));
    view.put("commandVersion", state.commandVersion == null ? 0 : state.commandVersion);
    boolean unanswered =
        state.commandVersion != null
            && view.path("report").path("version").asLong() < state.commandVersion;
    boolean expired =
        state.commandExpiresAt != null && state.commandExpiresAt.isBefore(Instant.now());
    view.put("waiting", unanswered && !expired);
    view.put("timedOut", unanswered && expired);
    if (state.requestId != null) view.put("requestId", state.requestId);
    return view;
  }

  public ObjectNode command(long routerId, JsonNode input) {
    em.find(Router.class, routerId, LockModeType.PESSIMISTIC_WRITE);
    if (!publisher.enabled())
      throw new ServiceUnavailableException("Routereinstellungen benötigen die MQTT-Anbindung.");
    if (input == null
        || !input.isObject()
        || input.size() != 3
        || !input.has("action")
        || !input.has("baseRevision")
        || !input.has("changes")) throw new BadRequestException("Ungültige Einstellungsanfrage.");
    ObjectNode view = status(routerId);
    if (!view.path("writable").asBoolean())
      throw new ClientErrorException(
          "Keine aktuellen Routereinstellungen. Bitte Verbindung prüfen.", 409);
    if (view.path("waiting").asBoolean())
      throw new ClientErrorException(
          "Der Router hat die vorherige Anfrage noch nicht beantwortet.", 409);
    JsonNode report = view.path("report");
    String revision = input.path("baseRevision").asText("");
    if (!revision.matches("[a-f0-9]{64}") || !revision.equals(report.path("revision").asText()))
      throw new ClientErrorException("Routereinstellungen wurden geändert. Bitte neu laden.", 409);
    String action = input.path("action").asText();
    if (!Set.of("apply", "confirm", "rollback", "refresh").contains(action))
      throw new BadRequestException("Ungültige Aktion.");
    JsonNode changes = input.path("changes");
    validateChanges(changes);
    if (action.equals("apply") ? changes.isEmpty() : !changes.isEmpty())
      throw new BadRequestException("Ungültige Änderungen für diese Aktion.");
    boolean pending = report.path("state").asText().equals("pendingConfirmation");
    if (Set.of("confirm", "rollback").contains(action)
        && report.path("pendingUntil").asLong() <= Instant.now().getEpochSecond()) {
      throw new ClientErrorException(
          "Bestätigungszeit ist abgelaufen. Bitte aktuelle Routerwerte neu laden.", 409);
    }
    if (action.equals("apply") && pending
        || Set.of("confirm", "rollback").contains(action) && !pending)
      throw new ClientErrorException("Bitte aktuellen Bestätigungsstatus neu laden.", 409);
    RouterSettingsState state = em.find(RouterSettingsState.class, routerId);
    long version =
        Math.max(
            System.currentTimeMillis(),
            Math.max(
                    state.commandVersion == null ? 0 : state.commandVersion,
                    report.path("version").asLong())
                + 1);
    state.commandVersion = version;
    state.commandExpiresAt = Instant.now().plusSeconds(125);
    state.requestId = UUID.randomUUID().toString();
    long now = Instant.now().getEpochSecond();
    ObjectNode payload = JSON.createObjectNode();
    payload.put("v", 1);
    payload.put("version", version);
    payload.put("requestId", state.requestId);
    payload.put("baseRevision", revision);
    payload.put("issuedAt", now);
    payload.put("expiresAt", now + 120);
    payload.put("action", action);
    payload.set("changes", changes);
    try {
      commands.fire(new SettingsCommandReady(routerId, JSON.writeValueAsBytes(payload)));
    } catch (Exception e) {
      throw new IllegalStateException("Routeranfrage konnte nicht vorbereitet werden.");
    }
    return status(routerId);
  }

  public static void validateChanges(JsonNode changes) {
    if (!changes.isObject()
        || changes.size() > CHANGES.size()
        || changes.has("forgetDevice") && changes.size() != 1)
      throw new BadRequestException("Ungültige Änderungen.");
    changes
        .fields()
        .forEachRemaining(
            entry -> {
              String field = entry.getKey();
              JsonNode value = entry.getValue();
              if (!CHANGES.contains(field))
                throw new BadRequestException("Unbekannte Einstellung.");
              if (BOOLS.contains(field)) {
                if (!value.isBoolean())
                  throw new BadRequestException("Schalter muss true oder false enthalten.");
                return;
              }
              if (field.equals("wifi")) {
                if (!value.isArray() || value.size() > 8)
                  throw new BadRequestException("Ungültige WLAN-Liste.");
                Set<String> seen = new HashSet<>();
                for (JsonNode wifi : value) {
                  if (!wifi.isObject()
                      || !wifi.path("section").asText().matches("[a-zA-Z0-9_]{1,63}")
                      || !seen.add(wifi.path("section").asText())
                      || wifi.size() < 2
                      || wifi.size() > 4)
                    throw new BadRequestException("Ungültige WLAN-Einstellung.");
                  wifi.fields()
                      .forEachRemaining(
                          e -> {
                            if (e.getKey().equals("hidden")) {
                              if (!e.getValue().isBoolean())
                                throw new BadRequestException(
                                    "WLAN-Sichtbarkeit muss true oder false enthalten.");
                              return;
                            }
                            if (!Set.of("section", "ssid", "password").contains(e.getKey())
                                || !e.getValue().isTextual())
                              throw new BadRequestException("Ungültiges WLAN-Feld.");
                            if (!e.getKey().equals("section"))
                              validateText(e.getKey(), e.getValue().asText());
                          });
                }
                return;
              }
              if (!value.isTextual())
                throw new BadRequestException("Einstellung muss Text enthalten.");
              validateText(field, value.asText());
            });
  }

  private static void validateText(String field, String value) {
    boolean valid =
        switch (field) {
          case "forgetDevice" ->
              value.matches("(?i)[0-9a-f]{2}(?::[0-9a-f]{2}){5}")
                  && !value.equalsIgnoreCase("00:00:00:00:00:00")
                  && (Integer.parseInt(value.substring(0, 2), 16) & 1) == 0;
          case "routerName" -> value.matches("[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?");
          case "mode" -> Set.of("GATEWAY", "REPEATER", "BRIDGE").contains(value);
          case "password", "guestPassword", "uplinkPassword" ->
              value.matches("[ -~]{8,63}|[a-fA-F0-9]{64}");
          case "ssid", "guestSsid", "uplinkSsid" ->
              !value.isBlank()
                  && value.getBytes(java.nio.charset.StandardCharsets.UTF_8).length <= 32
                  && value.codePoints().noneMatch(Character::isISOControl);
          case "uplinkRadio" -> value.matches("[a-zA-Z0-9_]{1,63}");
          case "lanIp", "gatewayIp" ->
              field.equals("gatewayIp") && value.isEmpty() || validIPv4(value);
          default -> false;
        };
    if (!valid) throw new BadRequestException("Ungültiger Wert für " + field + ".");
  }

  private static boolean validIPv4(String value) {
    if (!value.matches("(?:0|[1-9][0-9]{0,2})(?:\\.(?:0|[1-9][0-9]{0,2})){3}")) return false;
    String[] parts = value.split("\\.");
    for (String p : parts) if (Integer.parseInt(p) > 255) return false;
    int first = Integer.parseInt(parts[0]);
    return first > 0 && first < 224 && first != 127;
  }

  public void ingest(long routerId, String raw) {
    if (raw == null || raw.length() > 32768) return;
    try {
      JsonNode r = JSON.readTree(raw);
      long ts = r.path("ts").asLong();
      long now = Instant.now().getEpochSecond();
      if (!r.path("version").canConvertToLong()
          || r.path("version").asLong() < 0
          || !r.path("values").isObject()
          || !r.path("capabilities").isObject()
          || r.path("v").asInt() != 1
          || ts < now - 180
          || ts > now + 30
          || !r.path("revision").asText().matches("[a-f0-9]{64}")
          || !Set.of(
                  "ready",
                  "applied",
                  "pendingConfirmation",
                  "rolledBack",
                  "error",
                  "rejected",
                  "deviceForgotten")
              .contains(r.path("state").asText())) return;
      em.find(Router.class, routerId, LockModeType.PESSIMISTIC_WRITE);
      RouterSettingsState state = em.find(RouterSettingsState.class, routerId);
      if (state == null) {
        state = new RouterSettingsState();
        state.routerId = routerId;
        em.persist(state);
      }
      if (state.reportedAt != null && ts < state.reportedAt.getEpochSecond()) return;
      if (state.report != null
          && r.path("version").asLong() < JSON.readTree(state.report).path("version").asLong())
        return;
      // Project known sanitized fields: credentials, arbitrary nested data and raw
      // router commands can never be persisted or returned through the API.
      ObjectNode clean = JSON.createObjectNode();
      for (String name :
          List.of(
              "v", "ts", "version", "requestId", "state", "revision", "pendingUntil", "error")) {
        JsonNode v = r.get(name);
        if (v != null && v.isValueNode()) clean.set(name, v);
      }
      ObjectNode values = clean.putObject("values");
      for (String name : VALUES) {
        JsonNode v = r.path("values").get(name);
        if (v != null && v.isValueNode()) values.set(name, v);
      }
      ArrayNode wifi = values.putArray("wifi");
      JsonNode list = r.path("values").path("wifi");
      if (list.isArray())
        for (JsonNode w : list) {
          if (wifi.size() >= 8) break;
          ObjectNode item = wifi.addObject();
          for (String name :
              List.of("section", "ssid", "radio", "encryption", "active", "hidden")) {
            JsonNode v = w.get(name);
            if (v != null && v.isValueNode()) item.set(name, v);
          }
        }
      ObjectNode caps = clean.putObject("capabilities");
      for (String name :
          List.of(
              "routerName",
              "lanIp",
              "gatewayIp",
              "guestNetwork",
              "wifi",
              "repeater",
              "bridge",
              "updates",
              "profiling")) caps.put(name, r.path("capabilities").path(name).asBoolean());
      for (String listName : List.of("radios", "uplinkRadios")) {
        ArrayNode radios = caps.putArray(listName);
        for (JsonNode radio : r.path("capabilities").path(listName))
          if (radio.isTextual()
              && radio.asText().matches("[a-zA-Z0-9_]{1,63}")
              && radios.size() < 8) radios.add(radio.asText());
      }
      ObjectNode maintenance = clean.putObject("maintenance");
      for (String name : List.of("state", "day", "checkedAt", "error")) {
        JsonNode v = r.path("maintenance").get(name);
        if (v != null && v.isValueNode()) maintenance.set(name, v);
      }
      if (values.path("profiling").asBoolean()) {
        ObjectNode metrics = values.putObject("metrics");
        for (String name : List.of("load", "availableMb", "uptimeSeconds")) {
          JsonNode v = r.path("values").path("metrics").get(name);
          if (v != null && v.isNumber()) metrics.set(name, v);
        }
      }
      state.report = JSON.writeValueAsString(clean);
      state.reportedAt = Instant.ofEpochSecond(ts);
      if (state.forgetDeviceId != null
          && Objects.equals(state.commandVersion, r.path("version").asLong())
          && Objects.equals(state.requestId, r.path("requestId").asText())
          && r.path("state").asText().equals("deviceForgotten")) {
        ConnectedDevice d = em.find(ConnectedDevice.class, state.forgetDeviceId);
        if (d != null && d.getRouter() != null && d.getRouter().getId() == routerId) {
          d.setRemovedAt(Instant.now());
          d.setCustomName(null);
          for (String query :
              List.of(
                  "DELETE FROM DeviceTimeLimit l WHERE l.device.id = :id",
                  "DELETE FROM DevicePriority p WHERE p.deviceId = :id",
                  "DELETE FROM DevicePresetAssignment a WHERE a.deviceId = :id",
                  "DELETE FROM DeviceGroupMember m WHERE m.deviceId = :id"))
            em.createQuery(query).setParameter("id", d.getId()).executeUpdate();
          rulesChanged.fire(new RouterControlChanged());
          timeChanged.fire(new TimeControlChanged(routerId));
        }
        state.forgetDeviceId = null;
      }
      int restoredDevices = 0;
      for (JsonNode mac : r.path("reconnectedDevices"))
        if (mac.isTextual() && mac.asText().matches("(?i)[0-9a-f]{2}(?::[0-9a-f]{2}){5}"))
          restoredDevices += em.createQuery(
                  "UPDATE ConnectedDevice d SET d.removedAt = NULL WHERE d.router.id = :router AND"
                      + " lower(d.macAddress) = :mac AND d.removedAt IS NOT NULL")
              .setParameter("router", routerId)
              .setParameter("mac", mac.asText().toLowerCase(java.util.Locale.ROOT))
              .executeUpdate();
      if (restoredDevices > 0) rulesChanged.fire(new RouterControlChanged());
    } catch (Exception ignored) {
      /* Invalid reports never replace the last valid state. */
    }
  }
}
