package at.htlleonding.telemetry;

import at.htlleonding.control.RouterControlChanged;
import at.htlleonding.model.ActivityLog;
import at.htlleonding.model.ConnectedDevice;
import at.htlleonding.model.Router;
import at.htlleonding.repository.ConnectedDevicesRepository;
import jakarta.persistence.EntityManager;
import jakarta.enterprise.event.Event;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.util.List;
import java.util.Set;

import static at.htlleonding.telemetry.DnsIngestorTest.router;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.mockito.ArgumentMatchers.anyBoolean;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.*;

class DeviceIngestorTest {

    private static final String MAC = "aa:bb:cc:dd:ee:ff";

    private DeviceIngestor ingestor;
    private ConnectedDevicesRepository repository;
    private EntityManager entityManager;
    private Event<RouterControlChanged> controlChanged;
    private Router router;
    private ConnectedDevice device;

    @BeforeEach
    void setUp() {
        repository = mock(ConnectedDevicesRepository.class);
        entityManager = mock(EntityManager.class);
        ingestor = new DeviceIngestor();
        ingestor.deviceRepository = repository;
        ingestor.entityManager = entityManager;
        controlChanged = mock(Event.class);
        ingestor.controlChanged = controlChanged;
        router = router(1L);
        device = new ConnectedDevice();
        when(repository.syncDevice(eq(router), anyString(), anyString(), anyString(), anyBoolean(), anyString()))
                .thenReturn(device);
    }

    @Test
    void newReachableDeviceEmitsConnected() {
        when(repository.findByMac(router, MAC)).thenReturn(null);

        ingestor.ingest(router, snapshot("laptop", true));

        ActivityLog log = capturePersisted();
        assertEquals("CONNECTED", log.getEventType());
        assertEquals("laptop connected", log.getDetails());
        assertSame(router, log.getRouter());
        assertSame(device, log.getDevice());
        verify(controlChanged).fire(any(RouterControlChanged.class));
    }

    @Test
    void newUnreachableDeviceEmitsNothing() {
        when(repository.findByMac(router, MAC)).thenReturn(null);

        ingestor.ingest(router, snapshot("laptop", false));

        verify(entityManager, never()).persist(any());
        verify(controlChanged).fire(any(RouterControlChanged.class));
    }

    @Test
    void onlineDeviceGoingOfflineEmitsDisconnected() {
        when(repository.findByMac(router, MAC)).thenReturn(existing(true));

        ingestor.ingest(router, snapshot("laptop", false));

        ActivityLog log = capturePersisted();
        assertEquals("DISCONNECTED", log.getEventType());
        assertEquals("laptop disconnected", log.getDetails());
    }

    @Test
    void offlineDeviceComingBackEmitsConnected() {
        when(repository.findByMac(router, MAC)).thenReturn(existing(false));

        ingestor.ingest(router, snapshot("laptop", true));

        assertEquals("CONNECTED", capturePersisted().getEventType());
    }

    @Test
    void unchangedStateEmitsNothing() {
        // Covers the transport-switch case too: state comes from the DB, not from the previous transport
        when(repository.findByMac(router, MAC)).thenReturn(existing(true));

        ingestor.ingest(router, snapshot("laptop", true));

        verify(entityManager, never()).persist(any());
        verifyNoInteractions(controlChanged);
    }

    @Test
    void multipleNewDevicesRequestOneReconciliation() {
        ingestor.ingest(router, new DeviceSnapshot(List.of(
                new DeviceSnapshot.Lease(MAC, "192.168.1.20", "laptop"),
                new DeviceSnapshot.Lease("02:00:00:00:00:02", "192.168.1.21", "phone")),
                Set.of(), Set.of()));

        verify(controlChanged, times(1)).fire(any(RouterControlChanged.class));
    }

    @Test
    void normalizesMacHostnameAndConnectionType() {
        when(repository.findByMac(router, MAC)).thenReturn(existing(true));
        DeviceSnapshot snapshot = new DeviceSnapshot(
                List.of(new DeviceSnapshot.Lease("AA:BB:CC:DD:EE:FF", "192.168.1.20", "*")),
                Set.of(MAC),
                Set.of(MAC));

        ingestor.ingest(router, snapshot);

        verify(repository).syncDevice(router, MAC, "192.168.1.20", "Unbekannt", true, "WIFI");
    }

    @Test
    void offlineWifiDeviceKeepsItsConnectionType() {
        ConnectedDevice phone = existing(true);
        phone.setConnectionType("WIFI");
        when(repository.findByMac(router, MAC)).thenReturn(phone);

        ingestor.ingest(router, snapshot("iphone", false));

        verify(repository).syncDevice(router, MAC, "192.168.1.20", "iphone", false, "WIFI");
    }

    @Test
    void reachableDeviceOutsideWifiIsLan() {
        ConnectedDevice laptop = existing(true);
        laptop.setConnectionType("WIFI");
        when(repository.findByMac(router, MAC)).thenReturn(laptop);

        ingestor.ingest(router, snapshot("laptop", true));

        verify(repository).syncDevice(router, MAC, "192.168.1.20", "laptop", true, "LAN");
    }

    @Test
    void onlineDeviceMissingFromLeasesGoesOffline() {
        ConnectedDevice gone = existing(true);
        gone.setMacAddress("11:22:33:44:55:66");
        gone.setHostname("old-tablet");
        when(repository.findByMac(router, MAC)).thenReturn(existing(true));
        when(repository.findOnline(router)).thenReturn(List.of(gone));

        ingestor.ingest(router, snapshot("laptop", true));

        assertEquals(Boolean.FALSE, gone.getOnline());
        ActivityLog log = capturePersisted();
        assertEquals("old-tablet disconnected", log.getDetails());
    }

    @Test
    void emptyLeaseListMarksNothingOffline() {
        ingestor.ingest(router, new DeviceSnapshot(List.of(), Set.of(), Set.of()));

        verify(repository, never()).findOnline(any());
        verifyNoInteractions(controlChanged);
    }

    private DeviceSnapshot snapshot(String hostname, boolean reachable) {
        return new DeviceSnapshot(
                List.of(new DeviceSnapshot.Lease(MAC, "192.168.1.20", hostname)),
                reachable ? Set.of(MAC) : Set.of(),
                Set.of());
    }

    private ConnectedDevice existing(boolean online) {
        ConnectedDevice existing = new ConnectedDevice();
        existing.setMacAddress(MAC);
        existing.setOnline(online);
        return existing;
    }

    private ActivityLog capturePersisted() {
        ArgumentCaptor<ActivityLog> captor = ArgumentCaptor.forClass(ActivityLog.class);
        verify(entityManager).persist(captor.capture());
        return captor.getValue();
    }
}
