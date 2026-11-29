package at.htlleonding.boundary;

import at.htlleonding.control.SettingsControlService;
import at.htlleonding.services.CurrentRouter;
import com.fasterxml.jackson.databind.JsonNode;
import io.quarkus.security.Authenticated;
import jakarta.inject.Inject;
import jakarta.transaction.Transactional;
import jakarta.ws.rs.*;
import jakarta.ws.rs.core.MediaType;

@Path("/api/router-settings")
@Authenticated
@Produces(MediaType.APPLICATION_JSON)
@Consumes(MediaType.APPLICATION_JSON)
public class RouterSettingsResource {
  @Inject CurrentRouter currentRouter;
  @Inject SettingsControlService settings;
  @Inject jakarta.persistence.EntityManager em;
  @Inject jakarta.enterprise.event.Event<at.htlleonding.control.RouterControlChanged> dnsChanged;

  @PUT
  @Path("adblock")
  @Transactional
  public JsonNode adblock(JsonNode body) {
    long id = currentRouter.require().getId();
    if (body == null || !body.isObject() || body.size() != 1 || !body.path("enabled").isBoolean())
      throw new BadRequestException("Ungültiger Schutzschalter.");
    var config =
        em.createQuery(
                "SELECT c FROM Config c WHERE c.routerId = :id", at.htlleonding.model.Config.class)
            .setParameter("id", id)
            .getResultStream()
            .findFirst()
            .orElseThrow(() -> new NotFoundException("Routerkonfiguration fehlt."));
    config.setDnsBlocking(body.path("enabled").asBoolean());
    dnsChanged.fire(new at.htlleonding.control.RouterControlChanged());
    return settings.status(id);
  }

  @GET
  public JsonNode get() {
    return settings.status(currentRouter.require().getId());
  }

  @POST
  @Transactional
  public JsonNode command(JsonNode input) {
    return settings.command(currentRouter.require().getId(), input);
  }
}
