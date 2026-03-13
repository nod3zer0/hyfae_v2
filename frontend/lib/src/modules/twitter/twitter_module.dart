import 'package:flutter/material.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/module_host/module_descriptor.dart';

ModuleDescriptor createTwitterModule() {
  return const ModuleDescriptor(
    id: 'twitter',
    displayName: 'Twitter',
    description: 'Bridge and map tweet-like content into Hyfae timeline.',
    icon: Icons.alternate_email,
    actions: <ModuleAction>[
      ModuleAction(
        id: 'twitter.feed.refresh',
        label: 'Refresh feed',
        operation: BackendEndpoints.twitterRefresh,
      ),
      ModuleAction(
        id: 'twitter.post.by-tag',
        label: 'Post under tag',
        operation: BackendEndpoints.twitterPostByTag,
      ),
      ModuleAction(
        id: 'twitter.tag.follow',
        label: 'Follow tag',
        operation: BackendEndpoints.twitterFollowTag,
      ),
      ModuleAction(
        id: 'twitter.profile.open',
        label: 'Open profile',
        operation: BackendEndpoints.twitterProfileOpen,
      ),
    ],
  );
}
