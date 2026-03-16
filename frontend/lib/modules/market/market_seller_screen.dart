import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/wot_score_badge.dart';

class MarketSellerScreen extends StatelessWidget {
  const MarketSellerScreen({super.key, required this.sellerPubkey});

  final String sellerPubkey;

  @override
  Widget build(BuildContext context) {
    // Stub data — will be replaced by provider
    const double reputationScore = 4.2;
    const int totalListings = 7;
    const int completedOrders = 23;
    final String displayName = sellerPubkey.length > 12
        ? '${sellerPubkey.substring(0, 6)}...${sellerPubkey.substring(sellerPubkey.length - 6)}'
        : sellerPubkey;

    return Scaffold(
      appBar: AppBar(title: const Text('Seller Profile')),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: Column(
          children: <Widget>[
            // Avatar + Name
            Container(
              width: 72,
              height: 72,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: HyfaeColors.spore,
                border: Border.all(color: HyfaeColors.accent, width: 2),
              ),
              child: Center(
                child: AvatarWidget(
                  radius: 34,
                  initials: sellerPubkey.substring(0, 2).toUpperCase(),
                ),
              ),
            ),
            const SizedBox(height: 12),
            Text(
              displayName,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 16,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 4),
            const Text(
              'Network merchant',
              style: TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
            ),
            const SizedBox(height: 24),

            // Reputation card
            Container(
              padding: const EdgeInsets.all(16),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Column(
                children: <Widget>[
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: const <Widget>[
                      Text(
                        'Seller Reputation',
                        style: TextStyle(
                          color: HyfaeColors.textDim,
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      WotScoreBadge(score: reputationScore),
                    ],
                  ),
                  const SizedBox(height: 16),
                  _StatRow(label: 'Active listings', value: '$totalListings'),
                  _StatRow(label: 'Completed orders', value: '$completedOrders'),
                  _StatRow(label: 'Member since', value: '2024'),
                ],
              ),
            ),
            const SizedBox(height: 24),

            // Trust status
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.accentGlow,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: HyfaeColors.accentDim, width: 0.5),
              ),
              child: Row(
                children: const <Widget>[
                  Icon(Icons.verified_outlined, size: 18, color: HyfaeColors.accent),
                  SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      '3 of your trusted contacts have transacted with this seller.',
                      style: TextStyle(color: HyfaeColors.accent, fontSize: 11),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _StatRow extends StatelessWidget {
  const _StatRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: <Widget>[
          Text(label, style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12)),
          Text(
            value,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.w500,
            ),
          ),
        ],
      ),
    );
  }
}
