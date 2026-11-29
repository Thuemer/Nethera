package at.htlleonding.boundary;

import at.htlleonding.control.TimeScheduleChanges;
import at.htlleonding.model.Schedule;
import at.htlleonding.model.ScheduleAssignment;
import at.htlleonding.services.CurrentRouter;
import at.htlleonding.services.TimeTargets;
import io.quarkus.security.Authenticated;
import jakarta.inject.Inject;
import jakarta.persistence.EntityManager;
import jakarta.transaction.Transactional;
import jakarta.ws.rs.*;
import jakarta.ws.rs.core.MediaType;
import jakarta.ws.rs.core.Response;

import java.util.List;
import java.util.Objects;

// Assigns schedules to devices or groups of the caller's router; a paused assignment has no effect
@Authenticated
@Path("api/schedule-assignments")
@Produces(MediaType.APPLICATION_JSON)
@Consumes(MediaType.APPLICATION_JSON)
public class ScheduleAssignmentsResource {

    private static final List<String> STATUSES = List.of(ScheduleAssignment.STATUS_ACTIVE, ScheduleAssignment.STATUS_PAUSED);

    @Inject
    EntityManager em;

    @Inject
    CurrentRouter currentRouter;

    @Inject
    TimeTargets targets;

    @Inject
    TimeScheduleChanges timeChanges;

    @GET
    public List<AssignmentDto> getAll() {
        return currentRouter.router()
                .map(router -> em.createNamedQuery(ScheduleAssignment.QUERY_FIND_BY_ROUTER, ScheduleAssignment.class)
                        .setParameter("routerId", router.getId())
                        .getResultList().stream().map(ScheduleAssignmentsResource::toDto).toList())
                .orElse(List.of());
    }

    @POST
    @Transactional
    public Response create(AssignmentDto dto) {
        RequestValidation.requireBody(dto);
        Schedule schedule = currentRouter.owned(Schedule.class, dto.scheduleId(), "Zeitplan nicht gefunden");
        String type = targets.require(dto.targetType(), dto.targetId());
        String status = dto.status() == null ? ScheduleAssignment.STATUS_ACTIVE : RequestValidation.oneOf("status", dto.status(), STATUSES);

        boolean duplicate = em.createNamedQuery(ScheduleAssignment.QUERY_FIND_BY_TARGET, ScheduleAssignment.class)
                .setParameter("targetType", type)
                .setParameter("targetId", dto.targetId())
                .getResultStream()
                .anyMatch(a -> Objects.equals(a.getScheduleId(), schedule.getId()));
        if (duplicate) {
            throw new ClientErrorException("Dieser Zeitplan ist dem Ziel bereits zugewiesen", Response.Status.CONFLICT);
        }

        ScheduleAssignment assignment = new ScheduleAssignment();
        assignment.setScheduleId(schedule.getId());
        assignment.setTargetType(type);
        assignment.setTargetId(dto.targetId());
        assignment.setStatus(status);
        em.persist(assignment);
        timeChanges.changed(schedule.getRouterId());
        return Response.status(Response.Status.CREATED).entity(toDto(assignment)).build();
    }

    // Only the status can change; schedule and target stay fixed
    @PUT
    @Path("{id}")
    @Transactional
    public AssignmentDto update(@PathParam("id") Long id, AssignmentDto dto) {
        RequestValidation.requireBody(dto);
        ScheduleAssignment assignment = owned(id);
        assignment.setStatus(RequestValidation.oneOf("status", dto.status(), STATUSES));
        timeChanges.changed(routerOf(assignment));
        return toDto(assignment);
    }

    @DELETE
    @Path("{id}")
    @Transactional
    public Response delete(@PathParam("id") Long id) {
        ScheduleAssignment assignment = owned(id);
        long routerId = routerOf(assignment);
        em.remove(assignment);
        timeChanges.changed(routerId);
        return Response.noContent().build();
    }

    // An assignment belongs to the router of its schedule
    private ScheduleAssignment owned(Long id) {
        ScheduleAssignment assignment = id == null ? null : em.find(ScheduleAssignment.class, id);
        if (assignment == null) {
            throw new NotFoundException("Zuweisung nicht gefunden");
        }
        currentRouter.owned(Schedule.class, assignment.getScheduleId(), "Zuweisung nicht gefunden");
        return assignment;
    }

    private long routerOf(ScheduleAssignment assignment) {
        return em.find(Schedule.class, assignment.getScheduleId()).getRouterId();
    }

    static AssignmentDto toDto(ScheduleAssignment assignment) {
        return new AssignmentDto(assignment.getId(), assignment.getScheduleId(), assignment.getTargetType(),
                assignment.getTargetId(), assignment.getStatus());
    }

    public record AssignmentDto(Long id, Long scheduleId, String targetType, Long targetId, String status) {
    }
}
