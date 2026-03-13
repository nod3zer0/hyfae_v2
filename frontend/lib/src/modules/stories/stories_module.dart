import 'package:flutter/material.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/module_host/module_descriptor.dart';

ModuleDescriptor createStoriesModule() {
  return const ModuleDescriptor(
    id: 'stories',
    displayName: 'Stories',
    description: 'Nostr/Scuttlebutt story feed projection.',
    icon: Icons.auto_stories,
    actions: <ModuleAction>[
      ModuleAction(
        id: 'stories.feed.refresh',
        label: 'Refresh feed',
        operation: BackendEndpoints.storiesRefresh,
      ),
      ModuleAction(
        id: 'stories.feed.publish',
        label: 'Post short message',
        operation: BackendEndpoints.storiesPublish,
      ),
      ModuleAction(
        id: 'stories.video.attach',
        label: 'Attach short video',
        operation: BackendEndpoints.storiesUploadVideo,
      ),
    ],
  );
}
