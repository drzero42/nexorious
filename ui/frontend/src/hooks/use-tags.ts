import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import * as tagsApi from '@/api/tags';
import type { TagCreateData, TagUpdateData } from '@/api/tags';
import type { Tag, UserGame } from '@/types';
import { markLibraryChanged } from './stale-views';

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
