import 'package:flutter/material.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/module_host/module_descriptor.dart';

ModuleDescriptor createRedditModule() {
  return const ModuleDescriptor(
    id: 'reddit',
    displayName: 'Reddit',
    description: 'Project subreddits and threads into local graph views.',
    icon: Icons.forum,
    actions: <ModuleAction>[
      ModuleAction(
        id: 'reddit.feed.refresh',
        label: 'Refresh feed',
        operation: BackendEndpoints.redditRefresh,
      ),
      ModuleAction(
        id: 'reddit.forum.add',
        label: 'Add forum',
        operation: BackendEndpoints.redditForumAdd,
      ),
      ModuleAction(
        id: 'reddit.forum.subscribe',
        label: 'Subscribe forum',
        operation: BackendEndpoints.redditForumSubscribe,
      ),
      ModuleAction(
        id: 'reddit.forum.search',
        label: 'Search forums',
        operation: BackendEndpoints.redditForumSearch,
      ),
      ModuleAction(
        id: 'reddit.post.create',
        label: 'Create post',
        operation: BackendEndpoints.redditPostCreate,
      ),
      ModuleAction(
        id: 'reddit.thread.open',
        label: 'Open thread',
        operation: BackendEndpoints.redditThreadOpen,
      ),
    ],
  );
}
