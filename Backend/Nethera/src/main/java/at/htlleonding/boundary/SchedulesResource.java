package at.htlleonding.boundary;

import at.htlleonding.control.TimeScheduleChanges;
import at.htlleonding.model.Router;
import at.htlleonding.model.Schedule;
import at.htlleonding.model.ScheduleBudget;
import at.htlleonding.model.ScheduleWindow;
import at.htlleonding.services.CurrentRouter;
import io.quarkus.security.Authenticated;
import jakarta.inject.Inject;
import jakarta.persistence.EntityManager;
import jakarta.transaction.Transactional;
import jakarta.ws.rs.*;
import jakarta.ws.rs.core.MediaType;
import jakarta.ws.rs.core.Response;

import java.util.ArrayList;
import java.util.List;

// Reusable time plans of the caller's router (spec time-schedules)
@Authenticated
@Path("api/schedules")
@Produces(MediaType.APPLICATION_JSON)
@Consumes(MediaType.APPLICATION_JSON)
public class SchedulesResource {

    @Inject
    EntityManager em;

    @Inject
    CurrentRouter currentRouter;

    @Inject
    TimeScheduleChanges timeChanges;

    @GET
    public List<ScheduleDto> getAll() {
        return currentRouter.router()
                .map(router -> em.createNamedQuery(Schedule.QUERY_FIND_BY_ROUTER, Schedule.class)
                        .setParameter("routerId", router.getId())
                        .getResultList().stream().map(SchedulesResource::toDto).toList())
                .orElse(List.of());
    }

    @POST
    @Transactional
    public Response create(ScheduleDto dto) {
        Router router = currentRouter.require();
        Schedule schedule = new Schedule();
        schedule.setRouterId(router.getId());
        apply(schedule, dto);
        em.persist(schedule);
        timeChanges.changed(router.getId());
        return Response.status(Response.Status.CREATED).entity(toDto(schedule)).build();
    }

    // Replaces name, windows and budgets as a whole
    @PUT
    @Path("{id}")
    @Transactional
    public ScheduleDto update(@PathParam("id") Long id, ScheduleDto dto) {
        Schedule schedule = currentRouter.owned(Schedule.class, id, "Zeitplan nicht gefunden");
        apply(schedule, dto);
        timeChanges.changed(schedule.getRouterId());
        return toDto(schedule);
    }

    @DELETE
    @Path("{id}")
    @Transactional
    public Response delete(@PathParam("id") Long id) {
        Schedule schedule = currentRouter.owned(Schedule.class, id, "Zeitplan nicht gefunden");
        em.createQuery("DELETE FROM ScheduleAssignment a WHERE a.scheduleId = :id")
                .setParameter("id", id)
                .executeUpdate();
        em.remove(schedule);
        timeChanges.changed(schedule.getRouterId());
        return Response.noContent().build();
    }

    // Validates everything before touching the entity, so a 400 stores nothing
    private static void apply(Schedule schedule, ScheduleDto dto) {
        RequestValidation.requireBody(dto);
        String name = RequestValidation.name("name", dto.name());
        List<WindowDto> windowDtos = dto.windows() == null ? List.of() : dto.windows();
        List<BudgetDto> budgetDtos = dto.budgets() == null ? List.of() : dto.budgets();
        if (windowDtos.isEmpty() && budgetDtos.isEmpty()) {
            throw new BadRequestException("Ein Zeitplan braucht mindestens ein Sperrzeitfenster oder ein Tagesbudget");
        }
        if (windowDtos.size() > RequestValidation.MAX_WINDOWS) {
            throw new BadRequestException("Höchstens " + RequestValidation.MAX_WINDOWS + " Sperrzeitfenster pro Zeitplan");
        }

        List<ScheduleWindow> windows = new ArrayList<>();
        for (int i = 0; i < windowDtos.size(); i++) {
            WindowDto window = windowDtos.get(i);
            String field = "windows[" + i + "]";
            if (window == null) {
                throw new BadRequestException(field + " fehlt");
            }
            List<String> days = RequestValidation.weekdays(field + ".weekdays", window.weekdays());
            String from = RequestValidation.hhmm(field + ".from", window.from());
            String until = RequestValidation.hhmm(field + ".until", window.until());
            if (from.equals(until)) {
                throw new BadRequestException(field + ": Beginn und Ende dürfen nicht gleich sein");
            }
            windows.add(new ScheduleWindow(String.join(",", days), from, until));
        }

        List<ScheduleBudget> budgets = new ArrayList<>();
        List<List<String>> budgetDays = new ArrayList<>();
        for (int i = 0; i < budgetDtos.size(); i++) {
            BudgetDto budget = budgetDtos.get(i);
            String field = "budgets[" + i + "]";
            if (budget == null) {
                throw new BadRequestException(field + " fehlt");
            }
            List<String> days = RequestValidation.weekdays(field + ".weekdays", budget.weekdays());
            int minutes = RequestValidation.requiredMinutesPerDay(field + ".minutes", budget.minutes());
            budgetDays.add(days);
            budgets.add(new ScheduleBudget(String.join(",", days), minutes));
        }
        RequestValidation.uniqueWeekdays("budgets", budgetDays);

        schedule.setName(name);
        schedule.setWindows(windows);
        schedule.setBudgets(budgets);
    }

    static ScheduleDto toDto(Schedule schedule) {
        return new ScheduleDto(
                schedule.getId(),
                schedule.getName(),
                schedule.getWindows().stream()
                        .map(w -> new WindowDto(days(w.getWeekdays()), w.getFromTime(), w.getUntilTime()))
                        .toList(),
                schedule.getBudgets().stream()
                        .map(b -> new BudgetDto(days(b.getWeekdays()), b.getMinutes()))
                        .toList());
    }

    private static List<String> days(String stored) {
        return stored == null || stored.isBlank() ? List.of() : List.of(stored.split(","));
    }

    public record ScheduleDto(Long id, String name, List<WindowDto> windows, List<BudgetDto> budgets) {
    }

    public record WindowDto(List<String> weekdays, String from, String until) {
    }

    public record BudgetDto(List<String> weekdays, Integer minutes) {
    }
}
