import {
  useMutation,
  useQuery,
  useQueryClient,
  type UseMutationOptions,
} from '@tanstack/react-query';
import { api } from './api';
import type {
  ChallengeInput,
  CreateRoomInput,
  JoinRoomInput,
  PlaybackInput,
  RoomActionInput,
  RoomSnapshot,
  SubmitPlacementInput,
} from '../types/game';

export const roomKey = (code: string | undefined) => ['room', code?.toUpperCase()] as const;
export const spotifyStatusKey = ['spotify', 'status'] as const;

export function useSpotifyStatus() {
  return useQuery({
    queryKey: spotifyStatusKey,
    queryFn: api.getSpotifyStatus,
    retry: false,
    staleTime: 15_000,
  });
}

export function useInspectPlaylist() {
  return useMutation({
    mutationFn: api.inspectPlaylist,
  });
}

export function useRoom(code: string | undefined, viewerId: string | null) {
  return useQuery({
    queryKey: roomKey(code),
    queryFn: () => api.getRoom(code as string, viewerId),
    enabled: Boolean(code),
    refetchInterval: (query) => {
      const phase = query.state.data?.phase;
      if (!phase) return 1000;
      if (phase === 'listen' || phase === 'place' || phase === 'challenge') return 500;
      if (phase === 'lobby') return 1000;
      return 1500;
    },
    retry: false,
  });
}

export function useCreateRoom(
  options?: UseMutationOptions<{ code: string; playerId: string }, Error, CreateRoomInput>,
) {
  return useMutation({
    mutationFn: api.createRoom,
    ...options,
  });
}

export function useJoinRoom(
  options?: UseMutationOptions<{ code: string; playerId: string }, Error, JoinRoomInput>,
) {
  return useMutation({
    mutationFn: api.joinRoom,
    ...options,
  });
}

type SnapshotMutationOptions<TInput> = UseMutationOptions<RoomSnapshot, Error, TInput>;

function useRoomMutation<TInput extends { code: string }>(
  mutationFn: (input: TInput) => Promise<RoomSnapshot>,
  options?: SnapshotMutationOptions<TInput>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn,
    ...options,
    onSuccess: (data, variables, context) => {
      queryClient.setQueryData(roomKey(variables.code), data);
      queryClient.invalidateQueries({ queryKey: roomKey(variables.code) });
      options?.onSuccess?.(data, variables, undefined, context as never);
    },
  });
}

export function useStartGame(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.startGame, options);
}

export function useReadyPlayer(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.readyPlayer, options);
}

export function useMoveToPlace(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.moveToPlace, options);
}

export function useSubmitPlacement(options?: SnapshotMutationOptions<SubmitPlacementInput>) {
  return useRoomMutation(api.submitPlacement, options);
}

export function useChallengeTurn(options?: SnapshotMutationOptions<ChallengeInput>) {
  return useRoomMutation(api.challengeTurn, options);
}

export function useDeclineChallenge(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.declineChallenge, options);
}

export function useAdvanceFromReveal(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.advanceFromReveal, options);
}

export function useNextTurn(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.nextTurn, options);
}

export function useSkipSong(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.skipSong, options);
}

export function usePlayAgain(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.playAgain, options);
}

export function useBackToLobby(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.backToLobby, options);
}

export function useBuyCard() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: api.buyCard,
    onSuccess: (data, variables) => {
      queryClient.setQueryData(roomKey(variables.code), data.snapshot);
      queryClient.invalidateQueries({ queryKey: roomKey(variables.code) });
    },
  });
}

export function useNextListen(options?: SnapshotMutationOptions<RoomActionInput>) {
  return useRoomMutation(api.nextListen, options);
}

export function usePlaybackStarted() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: PlaybackInput) => api.playbackStarted(input),
    onSuccess: (data, variables) => {
      queryClient.setQueryData(roomKey(variables.code), data);
    },
  });
}

export function usePlaybackFailed() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: PlaybackInput) => api.playbackFailed(input),
    onSuccess: (data, variables) => {
      queryClient.setQueryData(roomKey(variables.code), data);
      queryClient.invalidateQueries({ queryKey: roomKey(variables.code) });
    },
  });
}

export function useLeaveRoom() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: api.leaveRoom,
    onSuccess: (_data, variables) => {
      queryClient.removeQueries({ queryKey: roomKey(variables.code) });
    },
  });
}
