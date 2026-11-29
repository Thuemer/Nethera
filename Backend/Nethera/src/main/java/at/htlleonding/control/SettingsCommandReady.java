package at.htlleonding.control;

// Transient event only: WLAN credentials are never persisted in the database.
public record SettingsCommandReady(long routerId, byte[] payload) {}
