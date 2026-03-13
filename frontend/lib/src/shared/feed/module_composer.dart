import 'package:flutter/material.dart';

class ModuleComposer extends StatelessWidget {
  const ModuleComposer({
    required this.hintText,
    required this.onSubmit,
    this.prefixIcon,
    this.maxLength = 280,
    super.key,
  });

  final String hintText;
  final ValueChanged<String> onSubmit;
  final IconData? prefixIcon;
  final int maxLength;

  @override
  Widget build(BuildContext context) {
    return Card(
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: Theme.of(context).colorScheme.outlineVariant),
      ),
      margin: const EdgeInsets.only(bottom: 12),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            if (prefixIcon != null) ...<Widget>[
              Padding(
                padding: const EdgeInsets.only(top: 12, right: 12),
                child: Icon(
                  prefixIcon,
                  color: Theme.of(context).colorScheme.primary,
                ),
              ),
            ] else ...<Widget>[
              Padding(
                padding: const EdgeInsets.only(top: 8, right: 12),
                child: CircleAvatar(
                  radius: 16,
                  backgroundColor: Theme.of(
                    context,
                  ).colorScheme.primaryContainer,
                  child: const Icon(Icons.person, size: 20),
                ),
              ),
            ],
            Expanded(
              child: _ComposerField(
                hintText: hintText,
                maxLength: maxLength,
                onSubmit: onSubmit,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _ComposerField extends StatefulWidget {
  const _ComposerField({
    required this.hintText,
    required this.onSubmit,
    required this.maxLength,
  });

  final String hintText;
  final int maxLength;
  final ValueChanged<String> onSubmit;

  @override
  State<_ComposerField> createState() => _ComposerFieldState();
}

class _ComposerFieldState extends State<_ComposerField> {
  final TextEditingController _controller = TextEditingController();

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _submit() {
    if (_controller.text.trim().isNotEmpty) {
      widget.onSubmit(_controller.text);
      _controller.clear();
    }
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      children: <Widget>[
        TextField(
          controller: _controller,
          maxLines: null,
          maxLength: widget.maxLength,
          decoration: InputDecoration(
            hintText: widget.hintText,
            border: InputBorder.none,
            enabledBorder: InputBorder.none,
            focusedBorder: InputBorder.none,
            contentPadding: const EdgeInsets.symmetric(vertical: 12),
            counterText: '',
          ),
          onSubmitted: (_) => _submit(),
        ),
        Row(
          mainAxisAlignment: MainAxisAlignment.end,
          children: <Widget>[
            IconButton(
              icon: const Icon(Icons.image_outlined),
              onPressed: () {}, // Add media logic
              visualDensity: VisualDensity.compact,
            ),
            IconButton(
              icon: const Icon(Icons.link),
              onPressed: () {}, // Add link logic
              visualDensity: VisualDensity.compact,
            ),
            const SizedBox(width: 8),
            FilledButton.tonal(onPressed: _submit, child: const Text('Post')),
          ],
        ),
      ],
    );
  }
}
