package at.htlleonding.control;

import at.htlleonding.model.*;
import com.fasterxml.jackson.annotation.JsonInclude;
import java.time.Instant;
import java.util.*;
import java.util.regex.Pattern;

// Desired state on nethera/<id>/config/time (design D5). Two sources build it:
// build(...) is the Phase A adapter for the daily per-device editor (DeviceTimeLimit),
// fromSchedules(...) resolves the Phase B schedules, assignments and overrides.
public record TimeDesiredState(String timezone, String untilClockSync, Map<String, Rule> devices) {
    private static final Pattern MAC = Pattern.compile("([0-9a-f]{2}:){5}[0-9a-f]{2}");
    private static final Pattern TIME = Pattern.compile("([01][0-9]|2[0-3]):[0-5][0-9](:00)?");
    public static final List<String> DAYS = List.of("MO", "TU", "WE", "TH", "FR", "SA", "SU");
    // Same limits as the router agent (router/agent/control_time.go); it refuses the whole message otherwise
    public static final int MAX_DEVICES = 100;
    public static final int MAX_WINDOWS_PER_DEVICE = 20;
    public record Window(List<String> days, String from, String until) {}
    // until = end in Unix seconds; null = until switched off
    public record OverrideEnd(Long until) {}
    // block/allow are left out when absent, so Phase A messages keep their exact content and version
    public record Rule(List<Window> windows, Map<String, Integer> budgets,
                       @JsonInclude(JsonInclude.Include.NON_NULL) OverrideEnd block,
                       @JsonInclude(JsonInclude.Include.NON_NULL) OverrideEnd allow) {
        public Rule(List<Window> windows, Map<String, Integer> budgets) {
            this(windows, budgets, null, null);
        }
    }

    // Effective rule per device (spec "Effective rule per device"): all active assignments of the
    // device and of its groups, and all overrides of the device and its groups that have not ended.
    // The router evaluates block > allow > windows > budget, so everything is sent and it picks.
    public static TimeDesiredState fromSchedules(long routerId, String timezone, String untilClockSync,
                                                 List<ConnectedDevice> devices, List<DeviceGroup> groups,
                                                 List<DeviceGroupMember> members, List<Schedule> schedules,
                                                 List<ScheduleAssignment> assignments, List<TimeOverride> overrides,
                                                 Instant now) {
        Map<Long, Schedule> scheduleById = new HashMap<>();
        for (Schedule schedule : schedules) {
            if (Objects.equals(schedule.getRouterId(), routerId)) scheduleById.put(schedule.getId(), schedule);
        }
        Set<Long> groupIds = new HashSet<>();
        for (DeviceGroup group : groups) {
            if (Objects.equals(group.getRouterId(), routerId)) groupIds.add(group.getId());
        }
        Map<Long, Set<Long>> groupsByDevice = new HashMap<>();
        for (DeviceGroupMember member : members) {
            if (groupIds.contains(member.getGroupId())) {
                groupsByDevice.computeIfAbsent(member.getDeviceId(), id -> new HashSet<>()).add(member.getGroupId());
            }
        }
        // Schedules per target, only active assignments of this router's schedules
        Map<String, List<Schedule>> schedulesByTarget = new HashMap<>();
        for (ScheduleAssignment assignment : assignments) {
            Schedule schedule = scheduleById.get(assignment.getScheduleId());
            if (schedule != null && ScheduleAssignment.STATUS_ACTIVE.equals(assignment.getStatus())) {
                schedulesByTarget.computeIfAbsent(target(assignment.getTargetType(), assignment.getTargetId()), k -> new ArrayList<>()).add(schedule);
            }
        }
        Map<String, List<TimeOverride>> overridesByTarget = new HashMap<>();
        for (TimeOverride override : overrides) {
            if (Objects.equals(override.getRouterId(), routerId) && override.activeAt(now)) {
                overridesByTarget.computeIfAbsent(target(override.getTargetType(), override.getTargetId()), k -> new ArrayList<>()).add(override);
            }
        }

        Map<String, Rule> result = new TreeMap<>();
        for (ConnectedDevice device : devices) {
            if (device.getRouter() == null || !Objects.equals(device.getRouter().getId(), routerId) || !device.isRouterData()) continue;
            List<String> targets = new ArrayList<>();
            targets.add(target(ScheduleAssignment.TARGET_DEVICE, device.getId()));
            groupsByDevice.getOrDefault(device.getId(), Set.of()).stream().sorted()
                    .forEach(groupId -> targets.add(target(ScheduleAssignment.TARGET_GROUP, groupId)));

            // A schedule reached twice (directly and through a group) counts once
            Map<Long, Schedule> applicable = new TreeMap<>();
            List<TimeOverride> applicableOverrides = new ArrayList<>();
            for (String target : targets) {
                schedulesByTarget.getOrDefault(target, List.of()).forEach(s -> applicable.put(s.getId(), s));
                applicableOverrides.addAll(overridesByTarget.getOrDefault(target, List.of()));
            }
            if (applicable.isEmpty() && applicableOverrides.isEmpty()) continue;

            String mac = device.getMacAddress() == null ? "" : device.getMacAddress().trim().toLowerCase(Locale.ROOT);
            if (!MAC.matcher(mac).matches()) continue; // cannot be enforced; the status shows it as not applied

            TreeSet<Window> windows = new TreeSet<>(Comparator.comparing(Window::from).thenComparing(Window::until)
                    .thenComparing(w -> String.join(",", w.days())));
            Map<String, Integer> budgets = new TreeMap<>(Comparator.comparingInt(DAYS::indexOf));
            for (Schedule schedule : applicable.values()) {
                for (ScheduleWindow window : schedule.getWindows()) {
                    windows.add(new Window(weekdays(window.getWeekdays()), window.getFromTime(), window.getUntilTime()));
                }
                for (ScheduleBudget budget : schedule.getBudgets()) {
                    for (String day : weekdays(budget.getWeekdays())) budgets.merge(day, budget.getMinutes(), Math::min);
                }
            }
            if (windows.size() > MAX_WINDOWS_PER_DEVICE) {
                throw new IllegalArgumentException("Gerät " + device.getId() + " hätte mehr als " + MAX_WINDOWS_PER_DEVICE + " Sperrzeitfenster");
            }
            Rule rule = new Rule(List.copyOf(windows), budgets,
                    combine(applicableOverrides, TimeOverride.MODE_BLOCK), combine(applicableOverrides, TimeOverride.MODE_ALLOW));
            if (result.putIfAbsent(mac, rule) != null) throw new IllegalArgumentException("Doppelte Geräte-MAC");
        }
        if (result.size() > MAX_DEVICES) throw new IllegalArgumentException("Höchstens " + MAX_DEVICES + " Geräte mit Zeitregel erlaubt");
        return new TimeDesiredState(timezone, untilClockSync, result);
    }

    // Overrides of one mode: the latest end wins, and one without end makes the whole override open-ended
    private static OverrideEnd combine(List<TimeOverride> overrides, String mode) {
        Long until = null;
        boolean any = false;
        for (TimeOverride override : overrides) {
            if (!mode.equals(override.getMode())) continue;
            if (override.getUntilTs() == null) return new OverrideEnd(null);
            long end = override.getUntilTs().getEpochSecond();
            until = any ? Math.max(until, end) : end;
            any = true;
        }
        return any ? new OverrideEnd(until) : null;
    }

    private static String target(String type, Long id) {
        return type + ":" + id;
    }

    // "MO,TU" -> [MO, TU] in week order; the API validates the stored value
    public static List<String> weekdays(String stored) {
        if (stored == null || stored.isBlank()) return List.of();
        Set<String> days = new TreeSet<>(Comparator.comparingInt(DAYS::indexOf));
        for (String day : stored.split(",")) days.add(day.trim());
        return List.copyOf(days);
    }

    public static TimeDesiredState build(long routerId, List<DeviceTimeLimit> limits) {
        Map<String, Rule> devices = new TreeMap<>();
        for (DeviceTimeLimit limit : limits) {
            var device = limit.getDevice();
            if (device == null || device.getRouter() == null || !Objects.equals(device.getRouter().getId(), routerId)
                    || !device.isRouterData() || !Boolean.TRUE.equals(limit.getRouterEnforcement())
                    || "paused".equals(limit.getStatus())) continue;
            if (!"active".equals(limit.getStatus())) throw new IllegalArgumentException("Ungültiger Regelstatus");
            String mac = device.getMacAddress() == null ? "" : device.getMacAddress().trim().toLowerCase(Locale.ROOT);
            if (!MAC.matcher(mac).matches()) throw new IllegalArgumentException("Gerät hat keine gültige MAC-Adresse");
            String from = time(limit.getBlockedFrom()), until = time(limit.getBlockedUntil());
            if ((from == null) != (until == null) || (from != null && from.equals(until))) {
                throw new IllegalArgumentException("Ungültiges Sperrzeitfenster");
            }
            int budget = limit.getDailyLimitMinutes() == null ? 0 : limit.getDailyLimitMinutes();
            if (budget < 0 || budget > 1440) throw new IllegalArgumentException("Ungültiges Tagesbudget");
            // Existing API: zero means unlimited, unlike zero on the agent wire.
            Map<String, Integer> budgets = new TreeMap<>();
            if (budget > 0) DAYS.forEach(day -> budgets.put(day, budget));
            List<Window> windows = from == null ? List.of() : List.of(new Window(DAYS, from, until));
            if (!windows.isEmpty() || !budgets.isEmpty()) {
                if (devices.putIfAbsent(mac, new Rule(windows, budgets)) != null) {
                    throw new IllegalArgumentException("Doppelte Geräte-MAC");
                }
            }
        }
        if (devices.size() > 100) throw new IllegalArgumentException("Höchstens 100 Geräte mit Zeitregel erlaubt");
        return new TimeDesiredState("Europe/Vienna", "OPEN", devices);
    }

    public static String time(String value) {
        if (value == null || value.isBlank()) return null;
        if (!TIME.matcher(value).matches()) throw new IllegalArgumentException("Uhrzeit muss HH:mm sein");
        return value.substring(0, 5);
    }
}
