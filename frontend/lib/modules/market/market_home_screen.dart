import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import 'market_order_screen.dart';

class MarketHomeScreen extends StatelessWidget {
  const MarketHomeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    const List<MarketItem> listings = <MarketItem>[
      MarketItem(
        id: '1',
        emoji: '🍄',
        title: "Lion's Mane — 500g fresh",
        seller: 'forest_lab',
        trustLabel: '3 contacts trust',
        trusted: true,
        price: '4,800 sats',
      ),
      MarketItem(
        id: '2',
        emoji: '🌿',
        title: 'Reishi extract tincture',
        seller: 'myco_apothecary',
        trustLabel: 'unverified',
        trusted: false,
        price: '12,000 sats',
      ),
      MarketItem(
        id: '3',
        emoji: '🧬',
        title: 'Raspberry Pi 5',
        seller: 'alice',
        trustLabel: '1 contact trusts',
        trusted: true,
        price: '120 sats',
      ),
    ];

    return Scaffold(
      appBar: AppBar(title: const Text('market')),
      body: ListView.builder(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        itemCount: listings.length,
        itemBuilder: (BuildContext context, int index) {
          final MarketItem item = listings[index];
          return GestureDetector(
            onTap: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => MarketOrderScreen(
                    item: item,
                  ),
                ),
              );
            },
            child: Container(
              margin: const EdgeInsets.only(bottom: 8),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(
                  color: item.trusted ? HyfaeColors.accent : HyfaeColors.border,
                  width: 0.5,
                ),
                boxShadow: item.trusted ? [
                  BoxShadow(
                    color: HyfaeColors.accent.withValues(alpha: 0.05),
                    blurRadius: 8,
                    spreadRadius: 1,
                  )
                ] : null,
              ),
              child: Row(
                children: <Widget>[
                  // Emoji image
                  Container(
                    width: 52,
                    height: 52,
                    decoration: BoxDecoration(
                      color: HyfaeColors.spore,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: HyfaeColors.border,
                        width: 0.5,
                      ),
                    ),
                    alignment: Alignment.center,
                    child: Text(
                      item.emoji,
                      style: const TextStyle(fontSize: 18),
                    ),
                  ),
                  const SizedBox(width: 10),

                  // Body
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(
                          item.title,
                          style: const TextStyle(
                            color: HyfaeColors.text,
                            fontSize: 12,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                        const SizedBox(height: 3),
                        Row(
                          children: <Widget>[
                            Text(
                              item.seller,
                              style: const TextStyle(
                                color: HyfaeColors.textMuted,
                                fontSize: 10,
                              ),
                            ),
                            const SizedBox(width: 4),
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 5,
                                vertical: 1,
                              ),
                              decoration: BoxDecoration(
                                color: item.trusted ? HyfaeColors.accentGlow : HyfaeColors.spore,
                                borderRadius: BorderRadius.circular(4),
                                border: Border.all(
                                  color: item.trusted
                                      ? HyfaeColors.accentDim
                                      : HyfaeColors.border,
                                  width: 0.5,
                                ),
                              ),
                              child: Text(
                                item.trustLabel,
                                style: TextStyle(
                                  color: item.trusted
                                      ? HyfaeColors.accent
                                      : HyfaeColors.textMuted,
                                  fontSize: 9,
                                  fontWeight: FontWeight.w500,
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 5),
                        Text(
                          '⚡ ${item.price}',
                          style: const TextStyle(
                            color: HyfaeColors.amber,
                            fontSize: 13,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }
}

class MarketItem {
  const MarketItem({
    required this.id,
    required this.emoji,
    required this.title,
    required this.seller,
    required this.trustLabel,
    required this.trusted,
    required this.price,
  });

  final String id;
  final String emoji;
  final String title;
  final String seller;
  final String trustLabel;
  final bool trusted;
  final String price;
}
