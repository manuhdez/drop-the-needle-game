import { useEffect, useRef } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../lib/api';
import { roomKey } from '../lib/queries';
import { useSpotifyPlayer } from '../spotify/SpotifyPlayerProvider';
import type { RoomSnapshot } from '../types/game';

export function HostPlaybackBridge({
  snapshot,
  viewerId,
}: {
  snapshot: RoomSnapshot;
  viewerId: string;
}) {
  const { deviceId, ready, activate, pause, errorVersion } = useSpotifyPlayer();
  const queryClient = useQueryClient();
  const playedKeyRef = useRef<string | null>(null);
  const activeKeyRef = useRef<string | null>(null);
  const stopTimerRef = useRef<number | null>(null);

  const activePhase = snapshot.phase === 'listen' || snapshot.phase === 'place';
  const playback = activePhase ? snapshot.turn?.hostPlayback ?? null : null;
  const playbackKey = playback ? `${playback.turnId}:${playback.listenIndex}` : '';

  // Register/clear the SDK device whenever it becomes available in the room so
  // the server can also pause it when a turn ends while this tab is idle.
  useEffect(() => {
    if (!deviceId || !ready) return;
    api
      .registerPlaybackDevice({
        code: snapshot.code,
        playerId: viewerId,
        turnId: '',
        listenIndex: 0,
        deviceId,
      })
      .catch(() => undefined);
  }, [deviceId, ready, snapshot.code, viewerId]);

  // Pause on unmount (leaving the room / switching host views).
  useEffect(
    () => () => {
      if (stopTimerRef.current !== null) {
        window.clearTimeout(stopTimerRef.current);
        stopTimerRef.current = null;
      }
      activeKeyRef.current = null;
      playedKeyRef.current = null;
      void pause();
    },
    [pause],
  );

  useEffect(() => {
    // The new effect owns the local stop timer from here on.
    if (stopTimerRef.current !== null) {
      window.clearTimeout(stopTimerRef.current);
      stopTimerRef.current = null;
    }

    if (!activePhase || !playback || !playbackKey) {
      if (activeKeyRef.current !== null) {
        activeKeyRef.current = null;
        playedKeyRef.current = null;
        void pause();
      }
      return;
    }

    if (!deviceId || !ready) {
      // The SDK dropped or is still connecting: forget the played key so the
      // remaining window can be resumed once the device is ready again.
      if (activeKeyRef.current !== null) {
        activeKeyRef.current = null;
        void pause();
      }
      playedKeyRef.current = null;
      return;
    }

    if (playedKeyRef.current === playbackKey) return;

    if (activeKeyRef.current !== null && activeKeyRef.current !== playbackKey) {
      void pause();
    }
    playedKeyRef.current = playbackKey;
    activeKeyRef.current = playbackKey;

    let cancelled = false;
    const key = playbackKey;
    const input = {
      code: snapshot.code,
      playerId: viewerId,
      turnId: playback.turnId,
      listenIndex: playback.listenIndex,
      deviceId,
    };

    const scheduleStop = (delayMs: number) => {
      if (stopTimerRef.current !== null) {
        window.clearTimeout(stopTimerRef.current);
      }
      stopTimerRef.current = window.setTimeout(() => {
        stopTimerRef.current = null;
        if (activeKeyRef.current === key) {
          void pause();
        }
      }, Math.max(0, delayMs));
    };

    const pauseIfInactiveOrOwned = () => {
      // Avoid pausing a newer segment when this stale async continuation
      // finishes after the key changed; still stop audio after unmount / phase
      // exit (activeKeyRef === null) or if this key is still the active one.
      if (activeKeyRef.current === null || activeKeyRef.current === key) {
        void pause();
      }
    };

    const start = async () => {
      try {
        activate();
        await api.registerPlaybackDevice(input);
        if (cancelled) {
          pauseIfInactiveOrOwned();
          return;
        }

        if (playback.listenStatus === 'ended') {
          void pause();
          return;
        }

        if (playback.listenStatus === 'playing') {
          // Host refresh mid-listen: replay the current segment only for the
          // time that remains according to the server clock.
          const remaining = playback.listenEndsAt - snapshot.serverNow;
          if (remaining <= 0) {
            void pause();
            return;
          }
          await api.playTrack(input);
          if (cancelled) {
            pauseIfInactiveOrOwned();
            return;
          }
          scheduleStop(Math.min(playback.durationMs, remaining));
          return;
        }

        // Pending listen: start playback and confirm it so the server opens the
        // listen window and placement timer.
        await api.playTrack(input);
        if (cancelled) {
          pauseIfInactiveOrOwned();
          return;
        }
        const updated = await api.playbackStarted(input);
        if (cancelled) {
          pauseIfInactiveOrOwned();
          return;
        }
        queryClient.setQueryData(roomKey(snapshot.code), updated);
        const listenEndsAt = updated.turn?.listenEndsAt ?? 0;
        const delay =
          listenEndsAt > 0
            ? Math.min(
                playback.durationMs,
                Math.max(0, listenEndsAt - updated.serverNow),
              )
            : playback.durationMs;
        scheduleStop(delay);
      } catch {
        // Play API failure or a stale segment: stop local audio and ask the
        // server to void the turn safely. Stale reports are rejected server-side.
        pauseIfInactiveOrOwned();
        try {
          const updated = await api.playbackFailed(input);
          queryClient.setQueryData(roomKey(snapshot.code), updated);
          queryClient.invalidateQueries({ queryKey: roomKey(snapshot.code) });
        } catch {
          // The turn may already have ended or the room may be gone.
        }
      }
    };
    void start();

    return () => {
      cancelled = true;
      if (stopTimerRef.current !== null) {
        window.clearTimeout(stopTimerRef.current);
        stopTimerRef.current = null;
      }
      if (activeKeyRef.current === key) {
        activeKeyRef.current = null;
        playedKeyRef.current = null;
      }
      void pause();
    };
    // listenStatus is intentionally not a dependency: the pending -> playing
    // transition updates the snapshot but must not restart the segment.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [
    activePhase,
    playbackKey,
    deviceId,
    ready,
    snapshot.code,
    viewerId,
    activate,
    pause,
    queryClient,
  ]);

  // If the SDK reports a playback/auth/init error while a segment is active,
  // void the turn server-side instead of waiting for the timer to expire.
  const handledErrorVersionRef = useRef(errorVersion);
  useEffect(() => {
    if (errorVersion === handledErrorVersionRef.current) return;
    handledErrorVersionRef.current = errorVersion;
    if (!activePhase || !playback || playback.listenStatus === 'ended') return;
    const input = {
      code: snapshot.code,
      playerId: viewerId,
      turnId: playback.turnId,
      listenIndex: playback.listenIndex,
      deviceId: deviceId ?? '',
    };
    void api
      .playbackFailed(input)
      .then((updated) => {
        queryClient.setQueryData(roomKey(snapshot.code), updated);
        queryClient.invalidateQueries({ queryKey: roomKey(snapshot.code) });
      })
      .catch(() => undefined);
  }, [
    errorVersion,
    activePhase,
    playback,
    snapshot.code,
    viewerId,
    deviceId,
    queryClient,
  ]);

  const timerDeadline = snapshot.turn?.timerDeadline ?? null;
  const turnId = snapshot.turn?.id ?? playback?.turnId ?? '';

  useEffect(() => {
    if (!activePhase || !timerDeadline) return;
    const remaining = Math.max(0, timerDeadline - snapshot.serverNow);
    const id = window.setTimeout(() => {
      void pause();
    }, remaining);
    return () => window.clearTimeout(id);
  }, [activePhase, timerDeadline, turnId, snapshot.serverNow, pause]);

  return null;
}
