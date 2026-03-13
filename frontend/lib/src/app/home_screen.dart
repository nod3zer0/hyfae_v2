import 'dart:async';

import 'package:flutter/material.dart';
import 'package:frontend/src/app/bootstrap.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/domain/feed_models.dart';
import 'package:frontend/src/module_host/module_descriptor.dart';
import 'package:frontend/src/shared/feed/feed_card.dart';
import 'package:frontend/src/shared/feed/module_composer.dart';

class HyfaeHomeScreen extends StatefulWidget {
  const HyfaeHomeScreen({required this.bootstrap, super.key});

  final AppBootstrap bootstrap;

  @override
  State<HyfaeHomeScreen> createState() => _HyfaeHomeScreenState();
}

class _HyfaeHomeScreenState extends State<HyfaeHomeScreen> {
  final List<EngineEvent> _events = <EngineEvent>[];
  final List<FeedItem> _feed = <FeedItem>[];
  StreamSubscription<EngineEvent>? _subscription;
  int _nextRequestId = 1;
  int _selectedModuleIndex = 0;

  @override
  void initState() {
    super.initState();
    _subscription = widget.bootstrap.engine.events.listen((EngineEvent event) {
      setState(() {
        _events.insert(0, event);
        if (_events.length > 25) {
          _events.removeRange(25, _events.length);
        }

        // Demo feed population: turn events into feed items so UI feels social.
        _appendMockFeed(event);
      });
    });
  }

  @override
  void dispose() {
    _subscription?.cancel();
    unawaited(widget.bootstrap.engine.shutdown());
    super.dispose();
  }

  Future<void> _sendAction(ModuleDescriptor module, ModuleAction action) async {
    await _sendOperation(
      module.id,
      action.operation,
      EngineOperationType.command,
    );
  }

  Future<void> _sendOperation(
    String moduleId,
    String operation,
    EngineOperationType type, [
    Map<String, Object?> payload = const <String, Object?>{},
  ]) async {
    final EngineRequest request = EngineRequest(
      requestId: _nextRequestId++,
      module: moduleId,
      operation: operation,
      type: type,
      payload: <String, Object?>{'source': 'flutter-ui', ...payload},
    );
    await widget.bootstrap.engine.send(request);
  }

  @override
  Widget build(BuildContext context) {
    final List<ModuleDescriptor> modules = widget.bootstrap.registry.modules;
    final ModuleDescriptor selectedModule = modules[_selectedModuleIndex];

    return Scaffold(
      appBar: AppBar(
        title: const Text('hyfae'),
        centerTitle: false,
        actions: <Widget>[
          Padding(
            padding: const EdgeInsets.only(right: 16),
            child: Center(
              child: Text(
                'nostr / scuttlebutt ffi',
                style: Theme.of(context).textTheme.labelMedium,
              ),
            ),
          ),
        ],
      ),
      body: Row(
        children: <Widget>[
          NavigationRail(
            selectedIndex: _selectedModuleIndex,
            useIndicator: true,
            labelType: NavigationRailLabelType.all,
            onDestinationSelected: (int index) {
              setState(() {
                _selectedModuleIndex = index;
              });
            },
            destinations: modules
                .map(
                  (ModuleDescriptor module) => NavigationRailDestination(
                    icon: Icon(module.icon),
                    label: Text(module.displayName),
                  ),
                )
                .toList(growable: false),
          ),
          const VerticalDivider(width: 1),
          Expanded(
            flex: 5,
            child: _ModuleWorkspace(
              module: selectedModule,
              feed: _feed,
              onAction: (ModuleAction action) =>
                  _sendAction(selectedModule, action),
              onSend:
                  (
                    String operation,
                    EngineOperationType type,
                    Map<String, Object?> payload,
                  ) => _sendOperation(
                    selectedModule.id,
                    operation,
                    type,
                    payload,
                  ),
            ),
          ),
          Expanded(
            flex: 3,
            child: Container(
              decoration: BoxDecoration(
                border: Border(
                  left: BorderSide(color: Theme.of(context).dividerColor),
                ),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Padding(
                    padding: const EdgeInsets.all(12),
                    child: Text(
                      'Engine Events',
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                  ),
                  const Divider(height: 1),
                  Expanded(
                    child: ListView.builder(
                      itemCount: _events.length,
                      itemBuilder: (BuildContext context, int index) {
                        final EngineEvent event = _events[index];
                        return ListTile(
                          dense: true,
                          title: Text('${event.module}.${event.operation}'),
                          subtitle: Text(
                            event.jobId == null
                                ? event.type
                                : '${event.type} • job ${event.jobId}',
                          ),
                          trailing: Text(event.requestId?.toString() ?? '-'),
                        );
                      },
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  void _appendMockFeed(EngineEvent event) {
    // Attach module id to metadata so we can filter per module view.
    final FeedAuthor author = FeedAuthor(
      id: 'user-${event.module}',
      displayName: '${event.module} user',
      handle: event.module,
    );

    final FeedItem item = FeedItem(
      id: 'post-${DateTime.now().microsecondsSinceEpoch}',
      author: author,
      timestamp: DateTime.now(),
      type: FeedItemType.textPost,
      content:
          '[${event.module}.${event.operation}] ${event.payload.isEmpty ? 'No payload' : event.payload.toString()}',
      stats: const FeedStats(likes: 3, comments: 1, reposts: 1),
      metadata: <String, Object?>{
        'module': event.module,
        'subheader': event.operation,
      },
    );

    _feed.insert(0, item);
    if (_feed.length > 50) {
      _feed.removeRange(50, _feed.length);
    }
  }
}

typedef SendModuleOperation =
    Future<void> Function(
      String operation,
      EngineOperationType type,
      Map<String, Object?> payload,
    );

class _ModuleWorkspace extends StatelessWidget {
  const _ModuleWorkspace({
    required this.module,
    required this.feed,
    required this.onAction,
    required this.onSend,
  });

  final ModuleDescriptor module;
  final List<FeedItem> feed;
  final Future<void> Function(ModuleAction action) onAction;
  final SendModuleOperation onSend;

  @override
  Widget build(BuildContext context) {
    final Widget modulePanel = switch (module.id) {
      'reddit' => _RedditPanel(onSend: onSend),
      'twitter' => _TwitterPanel(onSend: onSend),
      'stories' => _StoriesPanel(onSend: onSend),
      'wiki' => _WikiPanel(onSend: onSend),
      _ => const SizedBox.shrink(),
    };

    final Iterable<FeedItem> moduleFeed = feed.where(
      (FeedItem item) =>
          (item.metadata['module'] == null) ||
          (item.metadata['module']?.toString() == module.id),
    );

    return ListView(
      padding: const EdgeInsets.all(16),
      children: <Widget>[
        Row(
          children: <Widget>[
            Icon(module.icon),
            const SizedBox(width: 10),
            Text(
              module.displayName,
              style: Theme.of(context).textTheme.headlineSmall,
            ),
          ],
        ),
        const SizedBox(height: 6),
        Text(module.description),
        const SizedBox(height: 16),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: module.actions
              .map(
                (ModuleAction action) => FilledButton.tonal(
                  onPressed: () => onAction(action),
                  child: Text(action.label),
                ),
              )
              .toList(growable: false),
        ),
        const SizedBox(height: 20),
        modulePanel,
        const SizedBox(height: 16),
        Text('Feed', style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 8),
        ...moduleFeed.map(
          (FeedItem item) => FeedCard(item: item, onAction: (_) {}),
        ),
      ],
    );
  }
}

class _StoriesPanel extends StatefulWidget {
  const _StoriesPanel({required this.onSend});

  final SendModuleOperation onSend;

  @override
  State<_StoriesPanel> createState() => _StoriesPanelState();
}

class _StoriesPanelState extends State<_StoriesPanel> {
  final TextEditingController _messageController = TextEditingController();
  final TextEditingController _videoController = TextEditingController();
  double _timeLimitSeconds = 30;

  @override
  void dispose() {
    _messageController.dispose();
    _videoController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        SizedBox(
          height: 86,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            itemCount: 8,
            separatorBuilder: (_, __) => const SizedBox(width: 10),
            itemBuilder: (BuildContext context, int index) {
              return Column(
                children: <Widget>[
                  CircleAvatar(
                    radius: 26,
                    backgroundColor: Theme.of(
                      context,
                    ).colorScheme.primaryContainer,
                    child: Text('S$index'),
                  ),
                  const SizedBox(height: 6),
                  const Text('Story'),
                ],
              );
            },
          ),
        ),
        const SizedBox(height: 12),
        ModuleComposer(
          hintText: 'Post a short story...',
          onSubmit: (String text) => widget.onSend(
            BackendEndpoints.storiesPublish,
            EngineOperationType.command,
            <String, Object?>{
              'message': text,
              'timeLimitSec': _timeLimitSeconds.round(),
            },
          ),
          prefixIcon: Icons.auto_stories,
          maxLength: 280,
        ),
        Slider(
          min: 5,
          max: 120,
          divisions: 23,
          value: _timeLimitSeconds,
          onChanged: (double value) =>
              setState(() => _timeLimitSeconds = value),
        ),
        Row(
          children: <Widget>[
            Expanded(
              child: TextField(
                controller: _videoController,
                decoration: const InputDecoration(
                  labelText: 'Video uri',
                  hintText: 'ipfs://... or local artifact id',
                ),
              ),
            ),
            const SizedBox(width: 8),
            OutlinedButton(
              onPressed: () => widget.onSend(
                BackendEndpoints.storiesUploadVideo,
                EngineOperationType.job,
                <String, Object?>{
                  'videoUri': _videoController.text,
                  'timeLimitSec': _timeLimitSeconds.round(),
                },
              ),
              child: const Text('Upload video'),
            ),
          ],
        ),
      ],
    );
  }
}

class _TwitterPanel extends StatefulWidget {
  const _TwitterPanel({required this.onSend});

  final SendModuleOperation onSend;

  @override
  State<_TwitterPanel> createState() => _TwitterPanelState();
}

class _TwitterPanelState extends State<_TwitterPanel> {
  final TextEditingController _tagController = TextEditingController(
    text: 'nostr',
  );
  final TextEditingController _postController = TextEditingController();

  @override
  void dispose() {
    _tagController.dispose();
    _postController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Row(
          children: <Widget>[
            Expanded(
              child: TextField(
                controller: _tagController,
                decoration: const InputDecoration(
                  labelText: 'Tag',
                  prefixText: '#',
                ),
              ),
            ),
            const SizedBox(width: 8),
            FilledButton.tonal(
              onPressed: () => widget.onSend(
                BackendEndpoints.twitterFollowTag,
                EngineOperationType.command,
                <String, Object?>{'tag': _tagController.text},
              ),
              child: const Text('Follow tag'),
            ),
          ],
        ),
        const SizedBox(height: 8),
        ModuleComposer(
          hintText: "What's happening?",
          onSubmit: (String text) => widget.onSend(
            BackendEndpoints.twitterPostByTag,
            EngineOperationType.command,
            <String, Object?>{'tag': _tagController.text, 'content': text},
          ),
          prefixIcon: Icons.alternate_email,
          maxLength: 280,
        ),
        Align(
          alignment: Alignment.centerRight,
          child: OutlinedButton(
            onPressed: () => widget.onSend(
              BackendEndpoints.twitterRefresh,
              EngineOperationType.query,
              <String, Object?>{'tag': _tagController.text},
            ),
            child: const Text('Refresh tag feed'),
          ),
        ),
      ],
    );
  }
}

class _RedditPanel extends StatefulWidget {
  const _RedditPanel({required this.onSend});

  final SendModuleOperation onSend;

  @override
  State<_RedditPanel> createState() => _RedditPanelState();
}

class _RedditPanelState extends State<_RedditPanel> {
  final TextEditingController _forumController = TextEditingController();
  final TextEditingController _searchController = TextEditingController();
  final TextEditingController _titleController = TextEditingController();
  final TextEditingController _postController = TextEditingController();

  @override
  void dispose() {
    _forumController.dispose();
    _searchController.dispose();
    _titleController.dispose();
    _postController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        TextField(
          controller: _forumController,
          decoration: const InputDecoration(
            labelText: 'Forum name',
            hintText: 'e.g. mycology',
          ),
        ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: <Widget>[
            FilledButton.tonal(
              onPressed: () => widget.onSend(
                BackendEndpoints.redditForumAdd,
                EngineOperationType.command,
                <String, Object?>{'forum': _forumController.text},
              ),
              child: const Text('Add forum'),
            ),
            FilledButton.tonal(
              onPressed: () => widget.onSend(
                BackendEndpoints.redditForumSubscribe,
                EngineOperationType.command,
                <String, Object?>{'forum': _forumController.text},
              ),
              child: const Text('Subscribe forum'),
            ),
          ],
        ),
        const SizedBox(height: 8),
        Row(
          children: <Widget>[
            Expanded(
              child: TextField(
                controller: _searchController,
                decoration: const InputDecoration(
                  labelText: 'Search forums or posts',
                ),
              ),
            ),
            const SizedBox(width: 8),
            OutlinedButton(
              onPressed: () => widget.onSend(
                BackendEndpoints.redditForumSearch,
                EngineOperationType.query,
                <String, Object?>{'query': _searchController.text},
              ),
              child: const Text('Search'),
            ),
          ],
        ),
        const SizedBox(height: 8),
        ModuleComposer(
          hintText:
              'Create a post in ${_forumController.text.isEmpty ? 'forum' : _forumController.text}',
          onSubmit: (String body) => widget.onSend(
            BackendEndpoints.redditPostCreate,
            EngineOperationType.command,
            <String, Object?>{
              'forum': _forumController.text,
              'title': _titleController.text,
              'body': body,
            },
          ),
          prefixIcon: Icons.forum,
          maxLength: 500,
        ),
        TextField(
          controller: _titleController,
          decoration: const InputDecoration(labelText: 'Post title'),
        ),
      ],
    );
  }
}

class _WikiPanel extends StatefulWidget {
  const _WikiPanel({required this.onSend});

  final SendModuleOperation onSend;

  @override
  State<_WikiPanel> createState() => _WikiPanelState();
}

class _WikiPanelState extends State<_WikiPanel> {
  final TextEditingController _pageController = TextEditingController();
  final TextEditingController _contentController = TextEditingController();

  @override
  void dispose() {
    _pageController.dispose();
    _contentController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        TextField(
          controller: _pageController,
          decoration: const InputDecoration(labelText: 'Page title'),
        ),
        TextField(
          controller: _contentController,
          minLines: 4,
          maxLines: 8,
          decoration: const InputDecoration(
            labelText: 'Content (markdown/plain text)',
          ),
        ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: <Widget>[
            FilledButton.tonal(
              onPressed: () => widget.onSend(
                BackendEndpoints.wikiSearch,
                EngineOperationType.query,
                <String, Object?>{'query': _pageController.text},
              ),
              child: const Text('Search page'),
            ),
            FilledButton(
              onPressed: () => widget.onSend(
                BackendEndpoints.wikiCreate,
                EngineOperationType.command,
                <String, Object?>{
                  'title': _pageController.text,
                  'content': _contentController.text,
                },
              ),
              child: const Text('Create page'),
            ),
            OutlinedButton(
              onPressed: () => widget.onSend(
                BackendEndpoints.wikiEdit,
                EngineOperationType.command,
                <String, Object?>{
                  'title': _pageController.text,
                  'content': _contentController.text,
                },
              ),
              child: const Text('Save edit'),
            ),
            OutlinedButton(
              onPressed: () => widget.onSend(
                BackendEndpoints.wikiHistory,
                EngineOperationType.query,
                <String, Object?>{'title': _pageController.text},
              ),
              child: const Text('Page history'),
            ),
          ],
        ),
      ],
    );
  }
}
