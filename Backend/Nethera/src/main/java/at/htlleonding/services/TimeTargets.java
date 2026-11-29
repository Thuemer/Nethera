package at.htlleonding.services;

import at.htlleonding.model.DeviceGroup;
import at.htlleonding.model.ScheduleAssignment;
import jakarta.enterprise.context.RequestScoped;
import jakarta.inject.Inject;
import jakarta.ws.rs.BadRequestException;

import java.util.Locale;

// Checks a time-rule target (device or group) against the caller's router; foreign IDs are 404
@RequestScoped
public class TimeTargets {

    @Inject
    CurrentRouter currentRouter;

    // Returns the normalised type (DEVICE/GROUP); 400 for an unknown type, 404 for a foreign target
    public String require(String targetType, Long targetId) {
        String type = targetType == null ? "" : targetType.trim().toUpperCase(Locale.ROOT);
        switch (type) {
            case ScheduleAssignment.TARGET_DEVICE -> currentRouter.device(targetId);
            case ScheduleAssignment.TARGET_GROUP -> currentRouter.owned(DeviceGroup.class, targetId, "Gruppe nicht gefunden");
            default -> throw new BadRequestException("targetType muss DEVICE oder GROUP sein");
        }
        return type;
    }
}
