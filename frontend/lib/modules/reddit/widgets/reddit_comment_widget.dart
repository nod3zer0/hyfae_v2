import 'package:flutter/material.dart';

class RedditCommentWidget extends StatelessWidget {
  const RedditCommentWidget({
    super.key,
    required this.author,
    required this.content,
    required this.depth,
  });

  final String author;
  final String content;
  final int depth;

  @override
  Widget build(BuildContext context) {
    final int clampedDepth = depth.clamp(0, 4);
    final Color borderColor =
        Colors.primaries[clampedDepth % Colors.primaries.length];

    return Container(
      margin: EdgeInsets.only(left: clampedDepth * 12.0, top: 6, bottom: 6),
      padding: const EdgeInsets.only(left: 10),
      decoration: BoxDecoration(
        border: Border(left: BorderSide(color: borderColor, width: 3)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text('u/$author', style: Theme.of(context).textTheme.labelMedium),
          const SizedBox(height: 2),
          Text(content),
        ],
      ),
    );
  }
}
