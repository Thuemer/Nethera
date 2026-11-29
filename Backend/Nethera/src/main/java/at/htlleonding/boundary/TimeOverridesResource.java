package at.htlleonding.boundary;

import at.htlleonding.control.TimeScheduleChanges;
import at.htlleonding.model.Router;
import at.htlleonding.model.TimeOverride;
import at.htlleonding.services.CurrentRouter;
import at.htlleonding.services.TimeTargets;
import io.quarkus.security.Authenticated;
import jakarta.inject.Inject;
import jakarta.persistence.EntityManager;
import jakarta.transaction.Transactional;
import jakarta.ws.rs.*;
import jakarta.ws.rs.core.MediaType;
import jakarta.ws.rs.core.Response;

import java.time.Instant;
import java.util.List;

// Instant actions "Jetzt offline" (BLOCK) and "Jetzt freigeben" (ALLOW) for a device or group.
// One override per target; PUT replaces it. until null = until switched off.
@Authenticated
@Path("api/time-overrides")
@Produces(MediaType.APPLICATION_JSON)
@Consumes(MediaType.APPLICATION_JSON)
public class TimeOverridesResource {

    private static final List<String> MODES = List.of(TimeOverride.MODE_BLOCK, TimeOverride.MODE_ALLOW);

    @Inject
    EntityManager em;

    @Inject
    CurrentRouter currentRouter;

    @Inject
    TimeTargets targets;

    @Inject
    TimeScheduleChanges timeChanges;

    // Only overrides that still have an effect
    @GET
    public List<OverrideDto> getActive() {
        Instant now = Instant.now();
        return currentRouter.router()
                .map(router -> em.createNamedQuery(TimeOverride.QUERY_FIND_BY_ROUTER, TimeOverride.class)
                        .setParameter("routerId", router.getId())
                        .getResultList().stream().filter(o -> o.activeAt(now)).map(TimeOverridesResource::toDto).toList())
                .orElse(List.of());
    }

    @PUT
    @Path("{targetType}/{targetId}")
    @Transactional
    public OverrideDto put(@PathParam("targetType") String targetType, @PathParam("targetId") Long targetId, OverrideDto dto) {
        RequestValidation.requireBody(dto);
        Router router = currentRouter.require();
        String type = targets.require(targetType, targetId);
        String mode = RequestValidation.oneOf("mode", dto.mode(), MODES);
        Instant until = RequestValidation.futureOrNull("until", dto.until());

        TimeOverride override = find(type, targetId);
        boolean created = override == null;
        if (created) {
            override = new TimeOverride();
            override.setRouterId(router.getId());
            override.setTargetType(type);
            override.setTargetId(targetId);
        }
        override.setMode(mode);
        override.setUntilTs(until);
        if (created) {
            em.persist(override);
        }
        timeChanges.changed(router.getId());
        return toDto(override);
    }

    @DELETE
    @Path("{targetType}/{targetId}")
    @Transactional
    public Response delete(@PathParam("targetType") String targetType, @PathParam("targetId") Long targetId) {
        Router router = currentRouter.require();
        String type = targets.require(targetType, targetId);
        TimeOverride override = find(type, targetId);
        if (override == null) {
            throw new NotFoundException("Keine Sofortaktion für dieses Ziel");
        }
        em.remove(override);
        timeChanges.changed(router.getId());
        return Response.noContent().build();
    }

    private TimeOverride find(String type, Long targetId) {
        return em.createNamedQuery(TimeOverride.QUERY_FIND_BY_TARGET, TimeOverride.class)
                .setParameter("targetType", type)
                .setParameter("targetId", targetId)
                .getResultStream().findFirst().orElse(null);
    }

    static OverrideDto toDto(TimeOverride override) {
        return new OverrideDto(override.getTargetType(), override.getTargetId(), override.getMode(), override.getUntilTs());
    }

    public record OverrideDto(String targetType, Long targetId, String mode, Instant until) {
    }
}
