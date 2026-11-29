package at.htlleonding.boundary;

import at.htlleonding.model.ConnectedDevice;
import at.htlleonding.services.CurrentRouter;
import com.fasterxml.jackson.databind.JsonNode;
import io.quarkus.security.Authenticated;
import jakarta.inject.Inject;
import jakarta.transaction.Transactional;
import jakarta.ws.rs.*;
import jakarta.ws.rs.core.MediaType;

@Path("/api/device-management")
@Authenticated
@Produces(MediaType.APPLICATION_JSON)
@Consumes(MediaType.APPLICATION_JSON)
public class DeviceManagementResource {
  @Inject CurrentRouter currentRouter;
  @Inject at.htlleonding.control.SettingsControlService settings;
  @Inject jakarta.persistence.EntityManager em;

  private ConnectedDevice device(Long id) {
    return currentRouter.device(id);
  }

  @POST
  @Path("{id}/remove")
  @Transactional
  public JsonNode remove(@PathParam("id") Long id) {
    ConnectedDevice d = writableDevice(id);
    if ("lan".equalsIgnoreCase(d.getConnectionType()) && Boolean.TRUE.equals(d.getOnline()))
      throw new ClientErrorException(
          "Bitte das LAN-Kabel dieses Geräts zuerst trennen. Ein einzelnes LAN-Gerät kann ohne"
              + " Sperre nicht abgemeldet werden.",
          409);
    JsonNode status = settings.status(d.getRouter().getId());
    var json = new com.fasterxml.jackson.databind.ObjectMapper();
    var command =
        json.createObjectNode()
            .put("action", "apply")
            .put("baseRevision", status.path("report").path("revision").asText());
    command.putObject("changes").put("forgetDevice", d.getMacAddress());
    JsonNode result = settings.command(d.getRouter().getId(), command);
    em.find(at.htlleonding.model.RouterSettingsState.class, d.getRouter().getId()).forgetDeviceId =
        id;
    return result;
  }

  private ConnectedDevice writableDevice(Long id) {
    em.find(
        at.htlleonding.model.Router.class,
        currentRouter.require().getId(),
        jakarta.persistence.LockModeType.PESSIMISTIC_WRITE);
    return device(id);
  }

  public record NameDto(String displayName, String defaultName, String customName) {}

  private NameDto name(ConnectedDevice d) {
    return new NameDto(d.getHostname(), d.getDefaultHostname(), d.getCustomName());
  }

  @GET
  @Path("{id}/name")
  public NameDto readName(@PathParam("id") Long id) {
    return name(device(id));
  }

  @PUT
  @Path("{id}/name")
  @Transactional
  public NameDto rename(@PathParam("id") Long id, JsonNode input) {
    ConnectedDevice d = writableDevice(id);
    if (input == null || !input.isObject() || input.size() != 1 || !input.path("name").isTextual())
      throw new BadRequestException("Bitte einen Gerätenamen angeben.");
    String value = input.path("name").asText().strip();
    if (value.isEmpty()
        || value.codePointCount(0, value.length()) > 80
        || value.codePoints().anyMatch(Character::isISOControl))
      throw new BadRequestException(
          "Der Gerätename muss 1 bis 80 Zeichen ohne Steuerzeichen enthalten.");
    d.setCustomName(value);
    return name(d);
  }

  @DELETE
  @Path("{id}/name")
  @Transactional
  public NameDto resetName(@PathParam("id") Long id) {
    ConnectedDevice d = writableDevice(id);
    d.setCustomName(null);
    return name(d);
  }
}
