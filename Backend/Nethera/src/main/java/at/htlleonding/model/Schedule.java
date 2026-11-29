package at.htlleonding.model;

import jakarta.persistence.*;

import java.util.ArrayList;
import java.util.List;

// A reusable time plan of one router: blocked windows and daily budgets per weekday.
// Windows and budgets are value objects and are replaced as a whole on update.
@Entity
@Table(name = "schedule")
@NamedQuery(name = Schedule.QUERY_FIND_ALL, query = "SELECT s FROM Schedule s ORDER BY s.id")
@NamedQuery(name = Schedule.QUERY_FIND_BY_ROUTER, query = "SELECT s FROM Schedule s WHERE s.routerId = :routerId ORDER BY s.name, s.id")
public class Schedule implements RouterScoped {

    public static final String QUERY_FIND_ALL = "Schedule.findAll";
    public static final String QUERY_FIND_BY_ROUTER = "Schedule.findByRouter";

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "router_id", nullable = false)
    private Long routerId;

    @Column(nullable = false)
    private String name;

    @ElementCollection(fetch = FetchType.EAGER)
    @CollectionTable(name = "schedule_window", joinColumns = @JoinColumn(name = "schedule_id"))
    @OrderColumn(name = "position")
    private List<ScheduleWindow> windows = new ArrayList<>();

    @ElementCollection(fetch = FetchType.EAGER)
    @CollectionTable(name = "schedule_budget", joinColumns = @JoinColumn(name = "schedule_id"))
    @OrderColumn(name = "position")
    private List<ScheduleBudget> budgets = new ArrayList<>();

    public Long getId() {
        return id;
    }

    public void setId(Long id) {
        this.id = id;
    }

    @Override
    public Long getRouterId() {
        return routerId;
    }

    public void setRouterId(Long routerId) {
        this.routerId = routerId;
    }

    public String getName() {
        return name;
    }

    public void setName(String name) {
        this.name = name;
    }

    public List<ScheduleWindow> getWindows() {
        return windows;
    }

    // Replaces all windows; keeps the managed collection so Hibernate updates it in place
    public void setWindows(List<ScheduleWindow> windows) {
        this.windows.clear();
        if (windows != null) {
            this.windows.addAll(windows);
        }
    }

    public List<ScheduleBudget> getBudgets() {
        return budgets;
    }

    public void setBudgets(List<ScheduleBudget> budgets) {
        this.budgets.clear();
        if (budgets != null) {
            this.budgets.addAll(budgets);
        }
    }
}
