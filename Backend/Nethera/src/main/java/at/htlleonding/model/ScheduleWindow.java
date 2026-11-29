package at.htlleonding.model;

import jakarta.persistence.Column;
import jakarta.persistence.Embeddable;

import java.util.Objects;

// One blocked window of a schedule. weekdays is a comma list ("MO,TU,FR") of the days the
// window starts on; a window with from > until runs over midnight into the next day.
@Embeddable
public class ScheduleWindow {

    @Column(nullable = false)
    private String weekdays;

    // Local wall-clock time "HH:mm" in the router's time zone
    @Column(name = "from_time", nullable = false, length = 5)
    private String fromTime;

    @Column(name = "until_time", nullable = false, length = 5)
    private String untilTime;

    public ScheduleWindow() {
    }

    public ScheduleWindow(String weekdays, String fromTime, String untilTime) {
        this.weekdays = weekdays;
        this.fromTime = fromTime;
        this.untilTime = untilTime;
    }

    public String getWeekdays() {
        return weekdays;
    }

    public void setWeekdays(String weekdays) {
        this.weekdays = weekdays;
    }

    public String getFromTime() {
        return fromTime;
    }

    public void setFromTime(String fromTime) {
        this.fromTime = fromTime;
    }

    public String getUntilTime() {
        return untilTime;
    }

    public void setUntilTime(String untilTime) {
        this.untilTime = untilTime;
    }

    @Override
    public boolean equals(Object o) {
        return o instanceof ScheduleWindow w && Objects.equals(weekdays, w.weekdays)
                && Objects.equals(fromTime, w.fromTime) && Objects.equals(untilTime, w.untilTime);
    }

    @Override
    public int hashCode() {
        return Objects.hash(weekdays, fromTime, untilTime);
    }
}
