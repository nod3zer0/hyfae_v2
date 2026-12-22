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
import '../../src/core/contracts/backend_endpoints.dart';
import '../events/location_provider.dart';
import 'post_screen.dart';

final geoPostsProvider = FutureProvider.autoDispose<List<Post>>((ref) async {
  final payload = await ref
      .read(engineProvider)
      .query(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postGeoFeed,
        payload: const <String, Object?>{'limit': 100},
        retries: 2,
      );
  return (payload['posts'] as List? ?? const [])
      .whereType<Map>()
      .map((row) => PostSerializer.fromJson(row.cast<String, Object?>()))
      .where((post) => post.geohash.isNotEmpty)
      .toList(growable: false);
});

/// Local map of posts whose authors explicitly published a geohash.
class PostsMapScreen extends ConsumerStatefulWidget {
  const PostsMapScreen({super.key});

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
      appBar: AppBar(title: Text(l10n.postsMapTitle)),
      body: posts.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: CopyableErrorText(error.toString())),
        data: (items) {
          if (items.isEmpty) return Center(child: Text(l10n.postsMapEmpty));
          return FlutterMap(
            options: MapOptions(
              initialCenter: decodeGeohash(items.first.geohash),
              initialZoom: 11,
              onTap: (_, point) => _openNearest(point, items),
            ),
            children: [
              TileLayer(
                urlTemplate: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                userAgentPackageName: 'hyfae',
                tileProvider: NetworkTileProvider(),
              ),
              MarkerLayer(
                markers: [
                  for (final post in items)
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
