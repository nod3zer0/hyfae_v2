import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import 'bazaar_module.dart';

class BazaarHomeScreen extends ConsumerStatefulWidget {
  const BazaarHomeScreen({super.key});

  @override
  ConsumerState<BazaarHomeScreen> createState() => _BazaarHomeScreenState();
}

class _BazaarHomeScreenState extends ConsumerState<BazaarHomeScreen> with SingleTickerProviderStateMixin {
  late TabController _tabController;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 2, vsync: this);
  }

  @override
  void dispose() {
    _tabController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final bazaarState = ref.watch(bazaarItemsProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Scaffold(
      backgroundColor: Colors.black,
      appBar: AppBar(
        title: Text(l10n.bazaarTitle,
            style: const TextStyle(fontWeight: FontWeight.w600, color: Colors.greenAccent)),
        backgroundColor: Colors.black,
        bottom: TabBar(
          controller: _tabController,
          indicatorColor: Colors.greenAccent,
          labelColor: Colors.white,
          unselectedLabelColor: Colors.white54,
          tabs: [
            Tab(icon: const Icon(Icons.handshake), text: l10n.bazaarTabAvailable),
            Tab(icon: const Icon(Icons.record_voice_over), text: l10n.bazaarTabNeeded),
          ],
        ),
      ),
      body: bazaarState.when(
        data: (items) {
          final available = items.where((i) => i.type == 'available').toList();
          final needed = items.where((i) => i.type == 'needed').toList();

          return TabBarView(
            controller: _tabController,
            children: [
              _buildList(available, Icons.build_circle_outlined, Colors.greenAccent),
              _buildList(needed, Icons.search_outlined, Colors.orangeAccent),
            ],
          );
        },
        loading: () => const Center(child: CircularProgressIndicator(color: Colors.greenAccent)),
        error: (err, st) => Center(child: Text(l10n.bazaarLoadFailed(err.toString()), style: const TextStyle(color: Colors.redAccent))),
      ),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: 'bazaar_fab',
        onPressed: () {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(l10n.bazaarListingToolUnavailable)));
        },
        backgroundColor: Colors.green.shade800,
        foregroundColor: Colors.white,
        icon: const Icon(Icons.add_link),
        label: Text(l10n.bazaarAddResource),
      ),
    );
  }

  Widget _buildList(List<BazaarItem> items, IconData icon, Color primaryColor) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (items.isEmpty) {
      return Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            const Icon(Icons.nature, size: 64, color: Colors.white24),
            const SizedBox(height: 16),
            Text(l10n.bazaarQuietHere, style: const TextStyle(color: Colors.white54)),
          ],
        ),
      );
    }

    return ListView.builder(
      padding: const EdgeInsets.all(16),
      itemCount: items.length,
      itemBuilder: (context, index) {
        final item = items[index];
        final trustColor = item.trust > 0.8 ? Colors.greenAccent : (item.trust > 0.5 ? Colors.yellowAccent : Colors.redAccent);
        
        return Card(
          color: Colors.grey.shade900,
          margin: const EdgeInsets.only(bottom: 16),
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
          child: Padding(
            padding: const EdgeInsets.all(16.0),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(icon, color: primaryColor, size: 28),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        item.title,
                        style: const TextStyle(fontSize: 18, fontWeight: FontWeight.bold, color: Colors.white),
                      ),
                    ),
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                      decoration: BoxDecoration(
                        color: trustColor.withOpacity(0.1),
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: trustColor),
                      ),
                      child: Row(
                        children: [
                          Icon(Icons.shield, size: 14, color: trustColor),
                          const SizedBox(width: 4),
                          Text(
                            l10n.bazaarTrustBadge((item.trust * 100).toInt()),
                            style: TextStyle(color: trustColor, fontSize: 12, fontWeight: FontWeight.w600),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                Text(
                  item.description,
                  style: const TextStyle(color: Colors.white70, fontSize: 14),
                ),
                const SizedBox(height: 16),
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(l10n.bazaarOwner('${item.owner.substring(0, 12)}...'), style: const TextStyle(color: Colors.white38, fontSize: 12)),
                    TextButton(
                      onPressed: () {},
                      style: TextButton.styleFrom(foregroundColor: primaryColor),
                      child: Text(l10n.commonFollow),
                    ),
                  ],
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}
