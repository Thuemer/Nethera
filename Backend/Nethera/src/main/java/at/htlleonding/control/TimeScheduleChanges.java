package at.htlleonding.control;

import at.htlleonding.model.Router;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.enterprise.event.Event;
import jakarta.inject.Inject;
import jakarta.persistence.EntityManager;
import jakarta.persistence.LockModeType;
import jakarta.ws.rs.BadRequestException;

// Called inside the write transaction of everything that changes the Phase B time model
// (schedules, assignments, overrides, group membership, router time settings).
// Same steps as the Phase A editor: lock the router, prepare the new desired version so a status
// read right after the request cannot confirm the old one, publish after the commit.
// With nethera.time.source=legacy the schedules are not sent, so nothing happens.
@ApplicationScoped
public class TimeScheduleChanges {

    @Inject
    EntityManager em;

    @Inject
    TimeControlPublisher publisher;

    @Inject
    Event<TimeControlChanged> changed;

    public void changed(long routerId) {
        if (!publisher.schedulesActive()) {
            return;
        }
        em.find(Router.class, routerId, LockModeType.PESSIMISTIC_WRITE);
        try {
            publisher.prepare(routerId);
        } catch (IllegalArgumentException e) {
            // The router would refuse this state (e.g. too many windows for one device): roll back
            throw new BadRequestException(e.getMessage());
        }
        changed.fire(new TimeControlChanged(routerId));
    }
}
