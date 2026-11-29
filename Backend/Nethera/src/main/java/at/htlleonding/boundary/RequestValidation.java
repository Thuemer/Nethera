package at.htlleonding.boundary;

import jakarta.ws.rs.BadRequestException;

import java.time.DateTimeException;
import java.time.Instant;
import java.time.ZoneId;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.regex.Pattern;

// Turns bad client input into 400 instead of a NullPointerException (500) or garbage in the DB
final class RequestValidation {

    private static final Pattern TIME_OF_DAY = Pattern.compile("([01]\\d|2[0-3]):[0-5]\\d(:[0-5]\\d)?");
    private static final int MINUTES_PER_DAY = 24 * 60;
    // Schedules: strict HH:mm, as the router agent accepts it
    private static final Pattern HH_MM = Pattern.compile("([01]\\d|2[0-3]):[0-5]\\d");
    static final List<String> WEEKDAYS = List.of("MO", "TU", "WE", "TH", "FR", "SA", "SU");
    static final int MAX_NAME_LENGTH = 60;
    static final int MAX_WINDOWS = 20;

    private RequestValidation() {
    }

    static <T> T requireBody(T body) {
        if (body == null) {
            throw new BadRequestException("Request-Body fehlt");
        }
        return body;
    }

    // Empty is allowed (no time window); otherwise HH:mm as sent by <input type="time">
    static String timeOfDay(String field, String value) {
        if (value != null && !value.isBlank() && !TIME_OF_DAY.matcher(value).matches()) {
            throw new BadRequestException(field + " muss im Format HH:mm sein");
        }
        return value;
    }

    static Integer minutesPerDay(String field, Integer value) {
        if (value != null && (value < 0 || value > MINUTES_PER_DAY)) {
            throw new BadRequestException(field + " muss zwischen 0 und " + MINUTES_PER_DAY + " liegen");
        }
        return value;
    }

    // Required strict HH:mm
    static String hhmm(String field, String value) {
        if (value == null || !HH_MM.matcher(value.trim()).matches()) {
            throw new BadRequestException(field + " muss im Format HH:mm sein");
        }
        return value.trim();
    }

    // At least one weekday, only MO..SU, returned de-duplicated in week order
    static List<String> weekdays(String field, Collection<String> values) {
        if (values == null || values.isEmpty()) {
            throw new BadRequestException(field + ": mindestens ein Wochentag nötig");
        }
        Set<String> seen = new HashSet<>();
        for (String value : values) {
            String day = value == null ? "" : value.trim().toUpperCase(Locale.ROOT);
            if (!WEEKDAYS.contains(day)) {
                throw new BadRequestException(field + ": unbekannter Wochentag " + value);
            }
            seen.add(day);
        }
        List<String> result = new ArrayList<>();
        WEEKDAYS.stream().filter(seen::contains).forEach(result::add);
        return result;
    }

    // A weekday may appear in only one budget of a schedule
    static void uniqueWeekdays(String field, List<List<String>> weekdayLists) {
        Set<String> seen = new HashSet<>();
        for (List<String> days : weekdayLists) {
            for (String day : days) {
                if (!seen.add(day)) {
                    throw new BadRequestException(field + ": " + day + " kommt in mehreren Budgets vor");
                }
            }
        }
    }

    static int requiredMinutesPerDay(String field, Integer value) {
        if (value == null) {
            throw new BadRequestException(field + " fehlt");
        }
        return minutesPerDay(field, value);
    }

    static String name(String field, String value) {
        if (value == null || value.isBlank()) {
            throw new BadRequestException(field + " fehlt");
        }
        String trimmed = value.trim();
        if (trimmed.length() > MAX_NAME_LENGTH) {
            throw new BadRequestException(field + " darf höchstens " + MAX_NAME_LENGTH + " Zeichen haben");
        }
        return trimmed;
    }

    // IANA region IDs ("Europe/Vienna") or UTC; offsets like "+01:00" have no daylight saving rules
    static String timezone(String field, String value) {
        if (value == null || value.isBlank()) {
            throw new BadRequestException(field + " fehlt");
        }
        String id = value.trim();
        try {
            if (!id.equals("UTC") && (!id.contains("/") || !ZoneId.getAvailableZoneIds().contains(id))) {
                throw new DateTimeException(id);
            }
            ZoneId.of(id);
        } catch (DateTimeException e) {
            throw new BadRequestException(field + ": unbekannte Zeitzone " + id);
        }
        return id;
    }

    static String oneOf(String field, String value, List<String> allowed) {
        if (value == null || !allowed.contains(value)) {
            throw new BadRequestException(field + " muss " + String.join(" oder ", allowed) + " sein");
        }
        return value;
    }

    // null = open-ended; otherwise it must lie in the future
    static Instant futureOrNull(String field, Instant value) {
        if (value != null && !value.isAfter(Instant.now())) {
            throw new BadRequestException(field + " muss in der Zukunft liegen");
        }
        return value;
    }
}
