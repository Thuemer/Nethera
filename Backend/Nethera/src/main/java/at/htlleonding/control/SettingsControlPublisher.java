package at.htlleonding.control;

import at.htlleonding.telemetry.TelemetryConfig;
import at.htlleonding.telemetry.TelemetryMode;
import io.netty.handler.codec.mqtt.MqttQoS;
import io.smallrye.mutiny.Multi;
import io.smallrye.mutiny.operators.multi.processors.UnicastProcessor;
import io.smallrye.reactive.messaging.mqtt.MqttMessage;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.enterprise.event.*;
import jakarta.inject.Inject;
import org.eclipse.microprofile.reactive.messaging.*;

@ApplicationScoped
public class SettingsControlPublisher {
  @Inject TelemetryConfig config;
  private final UnicastProcessor<Message<byte[]>> outgoing = UnicastProcessor.create();

  @Outgoing("router-settings-config")
  Multi<Message<byte[]>> outgoing() {
    return outgoing;
  }

  public boolean enabled() {
    return config.mode() != TelemetryMode.SSH;
  }

  void publish(@Observes(during = TransactionPhase.AFTER_SUCCESS) SettingsCommandReady command) {
    if (enabled())
      outgoing.onNext(
          MqttMessage.of(
              "nethera/" + command.routerId() + "/config/settings",
              command.payload(),
              MqttQoS.AT_LEAST_ONCE,
              false));
  }
}
