import 'package:flutter/material.dart';

import '../feed/tags_screen.dart';

/// The existing subscription-management surface, without changing any interest
/// as a side effect of a purge or a limit preview.
///
/// The subscriptions sheet retired into the Tags screen (the
/// consolidation): the drawer's Tags destination IS the subscription
/// home now — aggregates, browse-tags, the alias catalogue, per-row
/// menus. This wrapper pushes that screen instead of the sheet; the
/// storage screens' "manage subscriptions" entry keeps its name and
/// its guarantee (opening it changes no interest).
void showStorageSubscriptions(BuildContext context) {
  Navigator.of(context).push(
    MaterialPageRoute<void>(
      builder: (_) => const TagsScreen(),
      settings: const RouteSettings(name: 'tags-screen'),
    ),
  );
}
