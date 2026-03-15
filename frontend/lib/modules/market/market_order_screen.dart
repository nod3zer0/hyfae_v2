import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wot_rating.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_hold_wrapper.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'market_home_screen.dart';
import 'market_order_provider.dart';

class MarketOrderScreen extends ConsumerStatefulWidget {
  const MarketOrderScreen({super.key, required this.item});

  final MarketItem item;

  @override
  ConsumerState<MarketOrderScreen> createState() => _MarketOrderScreenState();
}

class _MarketOrderScreenState extends ConsumerState<MarketOrderScreen> {
  final TextEditingController _notesController = TextEditingController();

  @override
  void dispose() {
    _notesController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final bool submitting = ref.watch(marketOrderProvider);
    final MarketOrderController controller = ref.read(
      marketOrderProvider.notifier,
    );

    return Scaffold(
      appBar: AppBar(title: const Text('Checkout')),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(16.0),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            // Item Summary Card
            Container(
              padding: const EdgeInsets.all(16),
              decoration: BoxDecoration(
                color: HyfaeColors.card,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Row(
                children: <Widget>[
                  Container(
                    width: 64,
                    height: 64,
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
                      widget.item.emoji,
                      style: const TextStyle(fontSize: 24),
                    ),
                  ),
                  const SizedBox(width: 16),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(
                          widget.item.title,
                          style: const TextStyle(
                            color: HyfaeColors.text,
                            fontSize: 14,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const SizedBox(height: 4),
                        Row(
                          children: <Widget>[
                            Text(
                              '@${widget.item.seller}',
                              style: const TextStyle(
                                color: HyfaeColors.textDim,
                                fontSize: 11,
                              ),
                            ),
                            const SizedBox(width: 8),
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 6,
                                vertical: 2,
                              ),
                              decoration: BoxDecoration(
                                color: widget.item.trusted ? HyfaeColors.accentGlow : HyfaeColors.spore,
                                borderRadius: BorderRadius.circular(4),
                                border: Border.all(
                                  color: widget.item.trusted
                                      ? HyfaeColors.accentDim
                                      : HyfaeColors.border,
                                  width: 0.5,
                                ),
                              ),
                              child: Text(
                                widget.item.trustLabel,
                                style: TextStyle(
                                  color: widget.item.trusted
                                      ? HyfaeColors.accent
                                      : HyfaeColors.textMuted,
                                  fontSize: 9,
                                  fontWeight: FontWeight.w500,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 24),
            
            // Payment Details
            const Text(
              'Total Due',
              style: TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 12,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 4),
            Text(
              '⚡ ${widget.item.price}',
              style: const TextStyle(
                color: HyfaeColors.amber,
                fontSize: 24,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 24),

            // Delivery Notes
            const Text(
              'Delivery Instructions (Optional)',
              style: TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 12,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 8),
            TextField(
              controller: _notesController,
              maxLines: 4,
              decoration: const InputDecoration(
                hintText: 'Add securely encrypted delivery notes...',
              ),
            ),
            const SizedBox(height: 32),

            // Action Button
            WotRatingHoldWrapper(
              onRatingSelected: (rating) async {
                await controller.completeOrder(
                  listingId: widget.item.id,
                  notes: _notesController.text,
                  rating: rating.score,
                );
                
                if (context.mounted) {
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Order placed successfully')),
                  );
                  Navigator.of(context).pop();
                }
              },
              child: FilledButton.icon(
                onPressed: submitting
                    ? null
                    : () async {
                        final WotRatingValue? rating = await WotRatingSheet.show(
                          context,
                          action: WotAction.reply,
                          targetPreview: PostPreviewWidget(
                            nickname: widget.item.seller,
                            contentSnippet: 'Purchasing: ${widget.item.title}',
                          ),
                        );

                        if (!context.mounted) {
                          return;
                        }

                        await controller.completeOrder(
                          listingId: widget.item.id,
                          notes: _notesController.text,
                          rating: rating?.score,
                        );
                        
                        if (context.mounted) {
                           ScaffoldMessenger.of(context).showSnackBar(
                             const SnackBar(content: Text('Order placed successfully')),
                           );
                           Navigator.of(context).pop();
                        }
                      },
                icon: submitting
                    ? const SizedBox(
                        height: 16,
                        width: 16,
                        child: CircularProgressIndicator(strokeWidth: 2, color: HyfaeColors.accent),
                      )
                    : const Icon(Icons.flash_on),
                label: const Text('Pay Invoice'),
                style: FilledButton.styleFrom(
                  padding: const EdgeInsets.symmetric(vertical: 16),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
