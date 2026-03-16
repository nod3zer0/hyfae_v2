import 'package:flutter/material.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/wot_score_badge.dart';

class MarketListingScreen extends StatelessWidget {
  const MarketListingScreen({super.key, required this.listingId});

  final String listingId;

  @override
  Widget build(BuildContext context) {
    const double sellerScore = 4.8;
    const bool isHighRep = sellerScore > 4.5;

    return Scaffold(
      appBar: AppBar(title: const Text('Listing')),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Trust Header
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(
                  color: isHighRep ? HyfaeColors.accent : HyfaeColors.border,
                  width: isHighRep ? 1.0 : 0.5,
                ),
                boxShadow: isHighRep ? [
                  BoxShadow(
                    color: HyfaeColors.accent.withValues(alpha: 0.1),
                    blurRadius: 10,
                    spreadRadius: 2,
                  )
                ] : null,
              ),
              child: Row(
                children: [
                  const Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Seller Reputation',
                        style: TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                      ),
                      SizedBox(height: 4),
                      Text(
                        'Verified Merchant',
                        style: TextStyle(color: HyfaeColors.text, fontSize: 14, fontWeight: FontWeight.bold),
                      ),
                    ],
                  ),
                  const Spacer(),
                  WotScoreBadge(score: sellerScore),
                ],
              ),
            ),
            const SizedBox(height: 20),
            Center(
              child: Container(
                width: 200,
                height: 200,
                decoration: BoxDecoration(
                  color: HyfaeColors.spore,
                  borderRadius: BorderRadius.circular(20),
                ),
                child: const Icon(Icons.shopping_bag_outlined, size: 80, color: HyfaeColors.accent),
              ),
            ),
            const SizedBox(height: 24),
            Text(
              'Listing $listingId',
              style: const TextStyle(color: HyfaeColors.text, fontSize: 20, fontWeight: FontWeight.bold),
            ),
            const SizedBox(height: 8),
            const Text(
              '⚡ 2,500 sats',
              style: TextStyle(color: HyfaeColors.amber, fontSize: 18, fontWeight: FontWeight.bold),
            ),
            const SizedBox(height: 16),
            const Text(
              'Detailed description of the product or service goes here. This listing is backed by the seller\'s reputation in the network.',
              style: TextStyle(color: HyfaeColors.textDim, fontSize: 12, height: 1.5),
            ),
          ],
        ),
      ),
      bottomNavigationBar: Padding(
        padding: const EdgeInsets.all(16),
        child: SafeArea(
          child: FilledButton(
            onPressed: () {
              ScaffoldMessenger.of(context).showSnackBar(
                const SnackBar(content: Text('Checkout coming soon')),
              );
            },
            child: const Text('Proceed to Checkout'),
          ),
        ),
      ),
    );
  }
}
