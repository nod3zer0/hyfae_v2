import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../theme/app_theme.dart';
import '../providers/topic_provider.dart';

class TopicAutocompleteOverlay extends ConsumerStatefulWidget {
  const TopicAutocompleteOverlay({
    super.key,
    required this.query,
    required this.onSelected,
    required this.layerLink,
  });

  final String query;
  final Function(String) onSelected;
  final LayerLink layerLink;

  @override
  ConsumerState<TopicAutocompleteOverlay> createState() => _TopicAutocompleteOverlayState();
}

class _TopicAutocompleteOverlayState extends ConsumerState<TopicAutocompleteOverlay> {
  @override
  Widget build(BuildContext context) {
    final suggestions = ref.read(topicTreeProvider.notifier).search(widget.query);

    if (suggestions.isEmpty) return const SizedBox.shrink();

    return CompositedTransformFollower(
      link: widget.layerLink,
      showWhenUnlinked: false,
      offset: const Offset(0, 50), // Adjust based on where it should appear
      child: Material(
        elevation: 8,
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(8),
        child: Container(
          constraints: const BoxConstraints(maxHeight: 200),
          width: 300,
          decoration: BoxDecoration(
            border: Border.all(color: HyfaeColors.border, width: 0.5),
            borderRadius: BorderRadius.circular(8),
          ),
          child: ListView.builder(
            padding: EdgeInsets.zero,
            shrinkWrap: true,
            itemCount: suggestions.length,
            itemBuilder: (context, index) {
              final topic = suggestions[index];
              return ListTile(
                dense: true,
                title: Text(
                  '#$topic',
                  style: const TextStyle(color: HyfaeColors.text, fontSize: 12),
                ),
                onTap: () => widget.onSelected(topic),
                hoverColor: HyfaeColors.accentGlow,
              );
            },
          ),
        ),
      ),
    );
  }
}
