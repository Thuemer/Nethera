package at.htlleonding.model;

import jakarta.persistence.Column;
import jakarta.persistence.Embeddable;

import java.util.Objects;

// Daily internet budget of a schedule for the listed weekdays ("MO,TU,FR").
// A weekday may appear in only one budget of a schedule; a missing weekday has no budget.
@Embeddable
public class ScheduleBudget {

    @Column(nullable = false)
    private String weekdays;

    @Column(nullable = false)
    private Integer minutes;

    public ScheduleBudget() {
    }

    public ScheduleBudget(String weekdays, Integer minutes) {
        this.weekdays = weekdays;
        this.minutes = minutes;
    }

    public String getWeekdays() {
        return weekdays;
    }

    public void setWeekdays(String weekdays) {
        this.weekdays = weekdays;
    }

    public Integer getMinutes() {
        return minutes;
    }

    public void setMinutes(Integer minutes) {
        this.minutes = minutes;
    }

    @Override
    public boolean equals(Object o) {
        return o instanceof ScheduleBudget b && Objects.equals(weekdays, b.weekdays) && Objects.equals(minutes, b.minutes);
    }

    @Override
    public int hashCode() {
        return Objects.hash(weekdays, minutes);
    }
}
