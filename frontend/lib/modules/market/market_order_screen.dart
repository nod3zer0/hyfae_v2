import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/models/wot_rating.dart';
import '../../shared/widgets/post_preview_widget.dart';
import '../../shared/widgets/wot_rating_sheet.dart';
import 'market_order_provider.dart';

class MarketOrderScreen extends ConsumerStatefulWidget {
  const MarketOrderScreen({super.key, required this.listingId});

  final String listingId;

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
      appBar: AppBar(title: const Text('Order')),
      body: Padding(
        padding: const EdgeInsets.all(16.0),
        child: Column(
          children: <Widget>[
            Text('Order for listing ${widget.listingId}'),
            const SizedBox(height: 12),
            TextField(
              controller: _notesController,
              maxLines: 4,
              decoration: InputDecoration(labelText: 'Delivery notes'),
            ),
            const SizedBox(height: 16),
            FilledButton.icon(
              onPressed: submitting
                  ? null
                  : () async {
                      final WotRatingValue? rating = await WotRatingSheet.show(
                        context,
                        action: WotAction.reply,
                        targetPreview: PostPreviewWidget(
                          nickname: 'Seller',
                          contentSnippet: 'Listing ${widget.listingId}',
                        ),
                      );

                      if (!context.mounted) {
                        return;
                      }

                      await controller.completeOrder(
                        listingId: widget.listingId,
                        notes: _notesController.text,
                        rating: rating?.score,
                      );
                    },
              icon: submitting
                  ? const SizedBox(
                      height: 16,
                      width: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.check_circle_outline),
              label: const Text('Complete order'),
            ),
          ],
        ),
      ),
    );
  }
}
