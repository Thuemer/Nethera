package at.htlleonding.control;

import at.htlleonding.model.*;
import at.htlleonding.model.TelemetryRecord.DataSource;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.*;

// Phase B resolution of schedules, groups and overrides into one rule per MAC (tasks 3.1/3.2)
class TimeScheduleDesiredStateTest {

    private static final Instant NOW = Instant.parse("2026-11-29T12:00:00Z");
    private static final String MAC = "aa:bb:cc:dd:ee:01";

    private final List<ConnectedDevice> devices = new ArrayList<>();
    private final List<DeviceGroup> groups = new ArrayList<>();
    private final List<DeviceGroupMember> members = new ArrayList<>();
    private final List<Schedule> schedules = new ArrayList<>();
    private final List<ScheduleAssignment> assignments = new ArrayList<>();
    private final List<TimeOverride> overrides = new ArrayList<>();
    private Router router;

    @BeforeEach
    void setUp() {
        router = router(1L);
        devices.add(device(12L, router, "AA:BB:CC:DD:EE:01"));
        groups.add(group(1L, 1L));
        groups.add(group(2L, 1L));
    }

    private TimeDesiredState build() {
        return TimeDesiredState.fromSchedules(1, "Europe/Vienna", "OPEN", devices, groups, members,
                schedules, assignments, overrides, NOW);
    }

    @Test
    void twoSchedulesOnOneDeviceAreUnited() {
        schedule(1L, 1L, List.of(new ScheduleWindow("MO,TU,WE,TH,FR,SA,SU", "21:00", "07:00")), List.of());
        schedule(2L, 1L, List.of(new ScheduleWindow("MO,TU,WE,TH,FR", "14:00", "16:00")), List.of());
        assign(1L, "DEVICE", 12L, "active");
        member(1L, 12L);
        assign(2L, "GROUP", 1L, "active");

        var rule = build().devices().get(MAC);
        assertEquals(List.of(
                new TimeDesiredState.Window(List.of("MO", "TU", "WE", "TH", "FR"), "14:00", "16:00"),
                new TimeDesiredState.Window(List.of("MO", "TU", "WE", "TH", "FR", "SA", "SU"), "21:00", "07:00")),
                rule.windows());
        assertNull(rule.block());
        assertNull(rule.allow());
    }

    @Test
    void smallestBudgetPerWeekdayWins() {
        schedule(1L, 1L, List.of(), List.of(new ScheduleBudget("MO,TU", 120), new ScheduleBudget("SA", 240)));
        schedule(2L, 1L, List.of(), List.of(new ScheduleBudget("MO", 60)));
        member(1L, 12L);
        assign(1L, "GROUP", 1L, "active");
        assign(2L, "DEVICE", 12L, "active");

        assertEquals(Map.of("MO", 60, "TU", 120, "SA", 240), build().devices().get(MAC).budgets());
    }

    @Test
    void pausedAssignmentHasNoEffect() {
        schedule(1L, 1L, List.of(new ScheduleWindow("MO", "21:00", "07:00")), List.of());
        assign(1L, "DEVICE", 12L, "paused");

        assertTrue(build().devices().isEmpty());
    }

    @Test
    void scheduleReachedTwiceCountsOnce() {
        schedule(1L, 1L, List.of(new ScheduleWindow("MO", "21:00", "07:00")), List.of());
        member(1L, 12L);
        member(2L, 12L);
        assign(1L, "DEVICE", 12L, "active");
        assign(1L, "GROUP", 1L, "active");
        assign(1L, "GROUP", 2L, "active");

        assertEquals(1, build().devices().get(MAC).windows().size());
    }

    @Test
    void blockAndAllowAreSentAndBlockKeepsTheLatestEnd() {
        member(1L, 12L);
        member(2L, 12L);
        override("DEVICE", 12L, "ALLOW", null);
        override("GROUP", 1L, "BLOCK", NOW.plusSeconds(600));
        override("GROUP", 2L, "BLOCK", NOW.plusSeconds(3600));

        var rule = build().devices().get(MAC);
        assertEquals(new TimeDesiredState.OverrideEnd(NOW.plusSeconds(3600).getEpochSecond()), rule.block());
        assertEquals(new TimeDesiredState.OverrideEnd(null), rule.allow());
    }

    @Test
    void openEndedOverrideBeatsTimedOneOfTheSameMode() {
        member(1L, 12L);
        override("DEVICE", 12L, "BLOCK", NOW.plusSeconds(600));
        override("GROUP", 1L, "BLOCK", null);

        assertEquals(new TimeDesiredState.OverrideEnd(null), build().devices().get(MAC).block());
    }

    @Test
    void expiredOverrideIsLeftOut() {
        override("DEVICE", 12L, "BLOCK", NOW.minusSeconds(1));

        assertTrue(build().devices().isEmpty());
    }

    @Test
    void deviceInTwoGroupsGetsBothSchedules() {
        schedule(1L, 1L, List.of(new ScheduleWindow("MO", "21:00", "07:00")), List.of());
        schedule(2L, 1L, List.of(new ScheduleWindow("TU", "14:00", "16:00")), List.of());
        member(1L, 12L);
        member(2L, 12L);
        assign(1L, "GROUP", 1L, "active");
        assign(2L, "GROUP", 2L, "active");

        assertEquals(2, build().devices().get(MAC).windows().size());
    }

    @Test
    void foreignRouterDataIsIgnored() {
        Router other = router(2L);
        devices.add(device(13L, other, "AA:BB:CC:DD:EE:02"));
        groups.add(group(3L, 2L));
        schedule(1L, 2L, List.of(new ScheduleWindow("MO", "21:00", "07:00")), List.of());
        assign(1L, "DEVICE", 12L, "active");     // foreign schedule on own device
        member(3L, 12L);                          // own device in a foreign group
        override("GROUP", 3L, "BLOCK", null);
        overrides.getLast().setRouterId(2L);

        assertTrue(build().devices().isEmpty());
    }

    @Test
    void devicesWithoutLiveRouterDataOrValidMacAreSkipped() {
        schedule(1L, 1L, List.of(new ScheduleWindow("MO", "21:00", "07:00")), List.of());
        assign(1L, "DEVICE", 12L, "active");
        devices.getFirst().setDataSource(DataSource.UNKNOWN);
        assertTrue(build().devices().isEmpty());

        devices.getFirst().setDataSource(DataSource.ROUTER);
        devices.getFirst().setMacAddress("not-a-mac");
        assertTrue(build().devices().isEmpty());
    }

    @Test
    void tooManyWindowsForOneDeviceFailsBeforePublishing() {
        for (long id = 1; id <= 3; id++) {
            List<ScheduleWindow> windows = new ArrayList<>();
            for (int minute = 0; minute < 8; minute++) {
                windows.add(new ScheduleWindow("MO", String.format("%02d:%02d", id, minute), "23:59"));
            }
            schedule(id, 1L, windows, List.of());
            assign(id, "DEVICE", 12L, "active");
        }
        assertThrows(IllegalArgumentException.class, this::build);
    }

    @Test
    void contentIsStableAndLeavesOutAbsentOverrides() {
        schedule(1L, 1L, List.of(new ScheduleWindow("FR,MO", "21:00", "07:00")), List.of(new ScheduleBudget("SU,MO", 90)));
        assign(1L, "DEVICE", 12L, "active");

        String first = TimeControlPublisher.content(build());
        assertEquals(first, TimeControlPublisher.content(build()));
        assertFalse(first.contains("block"));
        assertFalse(first.contains("allow"));
        assertTrue(first.contains("\"days\":[\"MO\",\"FR\"]"), first);
        assertTrue(first.contains("\"budgets\":{\"MO\":90,\"SU\":90}"), first);
    }

    @Test
    void openEndedOverrideIsSentAsNullUntil() {
        override("DEVICE", 12L, "BLOCK", null);
        String content = TimeControlPublisher.content(build());
        assertTrue(content.contains("\"block\":{\"until\":null}"), content);
    }

    // --- fixtures ---

    private static Router router(long id) {
        Router router = new Router();
        router.setId(id);
        return router;
    }

    private static ConnectedDevice device(long id, Router router, String mac) {
        ConnectedDevice device = new ConnectedDevice();
        device.setId(id);
        device.setRouter(router);
        device.setMacAddress(mac);
        device.setDataSource(DataSource.ROUTER);
        return device;
    }

    private static DeviceGroup group(long id, long routerId) {
        DeviceGroup group = new DeviceGroup();
        group.setId(id);
        group.setRouterId(routerId);
        return group;
    }

    private void member(long groupId, long deviceId) {
        DeviceGroupMember member = new DeviceGroupMember();
        member.setGroupId(groupId);
        member.setDeviceId(deviceId);
        members.add(member);
    }

    private void schedule(long id, long routerId, List<ScheduleWindow> windows, List<ScheduleBudget> budgets) {
        Schedule schedule = new Schedule();
        schedule.setId(id);
        schedule.setRouterId(routerId);
        schedule.setName("Plan " + id);
        schedule.setWindows(windows);
        schedule.setBudgets(budgets);
        schedules.add(schedule);
    }

    private void assign(long scheduleId, String type, long targetId, String status) {
        ScheduleAssignment assignment = new ScheduleAssignment();
        assignment.setScheduleId(scheduleId);
        assignment.setTargetType(type);
        assignment.setTargetId(targetId);
        assignment.setStatus(status);
        assignments.add(assignment);
    }

    private void override(String type, long targetId, String mode, Instant until) {
        TimeOverride override = new TimeOverride();
        override.setRouterId(1L);
        override.setTargetType(type);
        override.setTargetId(targetId);
        override.setMode(mode);
        override.setUntilTs(until);
        overrides.add(override);
    }
}
