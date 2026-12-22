import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/data_refresh_button.dart';
import '../../shared/providers/session_data_cache.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../events/location_provider.dart';
import 'post_screen.dart';

final geoPostsProvider =
    NotifierProvider.autoDispose<GeoPostsController, AsyncValue<List<Post>>>(
      GeoPostsController.new,
    );

class GeoPostsController extends SessionQueryController<List<Post>> {
  @override
  Object get cacheKey => 'geo-posts';

  @override
  Future<List<Post>> fetch() async {
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postGeoFeed,
          payload: const <String, Object?>{
            'limit': 100,
            '_priority': 'interactive',
          },
          retries: 2,
        );
    return (payload['posts'] as List? ?? const [])
        .whereType<Map>()
        .map((row) => PostSerializer.fromJson(row.cast<String, Object?>()))
        .where((post) => post.geohash.isNotEmpty)
        .toList(growable: false);
  }
}

/// Local map of posts whose authors explicitly published a geohash.
class PostsMapScreen extends ConsumerStatefulWidget {
  const PostsMapScreen({super.key, this.initialPost});

  /// The post whose location opened the map. It remains visible even when
  /// the bounded geo feed does not include it.
  final Post? initialPost;

  @override
  ConsumerState<PostsMapScreen> createState() => _PostsMapScreenState();
}

class _PostsMapScreenState extends ConsumerState<PostsMapScreen> {
  @override
  void initState() {
    super.initState();
    BuiltInMapCachingProvider.getOrCreateInstance(
      overrideFreshAge: const Duration(days: 7),
    );
  }

  void _openNearest(LatLng point, List<Post> posts) {
    const distance = Distance();
    Post? nearest;
    var nearestMeters = double.infinity;
    for (final post in posts) {
      final meters = distance(point, decodeGeohash(post.geohash));
      if (meters < nearestMeters) {
        nearestMeters = meters;
        nearest = post;
      }
    }
    if (nearest == null || nearestMeters > 50000) return;
    _openPost(nearest);
  }

  void _openPost(Post post) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(builder: (_) => PostScreen(postId: post.id)),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final posts = ref.watch(geoPostsProvider);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.postsMapTitle),
        actions: [
          DataRefreshButton(
            onRefresh: () => ref.read(geoPostsProvider.notifier).refresh(),
          ),
        ],
      ),
      body: posts.when(
        skipError: posts.hasValue,
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: CopyableErrorText(error.toString())),
        data: (items) {
          final initial = widget.initialPost;
          final mapped =
              initial == null || items.any((post) => post.id == initial.id)
              ? items
              : <Post>[initial, ...items];
          if (mapped.isEmpty) {
            return Center(child: Text(l10n.postsMapEmpty));
          }
          final centerPost = initial ?? mapped.first;
          return FlutterMap(
            options: MapOptions(
              initialCenter: decodeGeohash(centerPost.geohash),
              initialZoom: initial == null ? 11 : 13,
              onTap: (_, point) => _openNearest(point, mapped),
            ),
            children: [
              TileLayer(
                urlTemplate: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                userAgentPackageName: 'hyfae',
                tileProvider: NetworkTileProvider(),
              ),
              MarkerLayer(
                markers: [
                  for (final post in mapped)
                    Marker(
                      point: decodeGeohash(post.geohash),
                      width: 42,
                      height: 42,
                      child: GestureDetector(
                        onTap: () => _openPost(post),
                        child: Tooltip(
                          message: post.content,
                          child: const Icon(
                            Icons.article_outlined,
                            size: 34,
                            color: HyfaeTokens.accent,
                          ),
                        ),
                      ),
                    ),
                ],
              ),
              SafeArea(
                child: ExpandableAttributionLayer(
                  alignment: Alignment.bottomLeft,
                  initialExpansionDuration: null,
                  forceInitialExpansionDurationElapse: false,
                  expandedBuilder: (_) =>
                      const Text('© OpenStreetMap contributors'),
                ),
              ),
            ],
          );
        },
      ),
    );
  }
}
