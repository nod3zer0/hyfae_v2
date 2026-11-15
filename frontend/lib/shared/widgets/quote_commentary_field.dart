import 'package:flutter/material.dart';

/// A quote sheet's text controller belongs to the field. Disposing it
/// when showModalBottomSheet's future resolves is too early: the exit
/// animation still rebuilds the text field and hits the disposed
/// controller.
class QuoteCommentaryField extends StatefulWidget {
  const QuoteCommentaryField({
    super.key,
    required this.onChanged,
    required this.style,
    required this.decoration,
  });

  final ValueChanged<String> onChanged;
  final TextStyle style;
  final InputDecoration decoration;

  @override
  State<QuoteCommentaryField> createState() => _QuoteCommentaryFieldState();
}

class _QuoteCommentaryFieldState extends State<QuoteCommentaryField> {
  late final TextEditingController _controller = TextEditingController();

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => TextField(
    controller: _controller,
    onChanged: widget.onChanged,
    maxLines: 3,
    autofocus: true,
    style: widget.style,
    decoration: widget.decoration,
  );
}
