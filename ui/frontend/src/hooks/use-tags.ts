import { useQuery, useMutation, useMutationState, useQueryClient } from '@tanstack/react-query';
import { getUserGame } from '@/api/games';
import * as tagsApi from '@/api/tags';
import type { TagCreateData, TagUpdateData } from '@/api/tags';
import type { Tag, UserGame } from '@/types';
import { markLibraryChanged } from './stale-views';
import { changeUserGameKey, gameKeys } from './use-games';

// Query Keys
export const tagKeys = {
  all: ['tags'] as const,
  lists: () => [...tagKeys.all, 'list'] as const,
};

// Query Hooks
export function useAllTags() {
  return useQuery<Tag[], Error>({
    queryKey: tagKeys.lists(),
    queryFn: () => tagsApi.getAllTags(),
  });
}

// Mutation Hooks
export function useCreateTag() {
  const queryClient = useQueryClient();

  return useMutation<Tag, Error, TagCreateData>({
    mutationFn: (data) => tagsApi.createTag(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: tagKeys.lists() });
    },
  });
}

export function useUpdateTag() {
  const queryClient = useQueryClient();

  return useMutation<Tag, Error, { id: string; data: TagUpdateData }>({
    mutationFn: ({ id, data }) => tagsApi.updateTag(id, data),
    onSuccess: () => {
      // Game lists and details carry each Game's tags.
      markLibraryChanged(queryClient);
    },
  });
}

export function useDeleteTag() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, string>({
    mutationFn: (id) => tagsApi.deleteTag(id),
    onSuccess: () => {
      markLibraryChanged(queryClient);
    },
  });
}

export function useReplaceUserGameTags() {
  const queryClient = useQueryClient();

  return useMutation<UserGame, Error, { userGameId: string; tags: string[] }>({
    mutationFn: ({ userGameId, tags }) => tagsApi.replaceUserGameTags(userGameId, tags),
    onSuccess: () => {
      markLibraryChanged(queryClient);
    },
  });
}

/** A tag put on a game or taken off it, by name; a new name creates the tag. */
export interface TagChange {
  name: string;
  tagged: boolean;
}

/**
 * Changes a game's tags one at a time. The server only replaces the whole set,
 * so the changes to a game run one after another, each on the tags the server
 * has by then: none is lost, however quickly they are made and whatever is on
 * screen. `pending` holds the changes not saved yet, oldest first.
 */
export function useChangeUserGameTag(userGameId: string) {
  const queryClient = useQueryClient();
  const changeKey = changeUserGameKey(userGameId);
  const mutationKey = [...changeKey, 'tag'];

  const { mutateAsync: changeTag } = useMutation<UserGame, Error, TagChange>({
    mutationKey,
    scope: { id: changeKey.join(':') },
    mutationFn: async ({ name, tagged }) => {
      const { tags = [] } = await getUserGame(userGameId);
      const others = tags
        .map((tag) => tag.name)
        .filter((other) => other.toLowerCase() !== name.toLowerCase());
      return tagsApi.replaceUserGameTags(userGameId, tagged ? [...others, name] : others);
    },
    onSuccess: (updated) => {
      markLibraryChanged(queryClient);
      queryClient.setQueryData(gameKeys.detail(userGameId), updated);
    },
    onError: () => {
      void queryClient.invalidateQueries({ queryKey: gameKeys.detail(userGameId) });
    },
  });
  const pending = useMutationState({
    filters: { mutationKey, status: 'pending' },
    select: (mutation) => mutation.state.variables as TagChange,
  });

  return { changeTag, pending };
}
