import 'package:flutter/material.dart';

import '../theme/app_theme.dart';
import 'avatar_widget.dart';

class PostPreviewWidget extends StatelessWidget {
  const PostPreviewWidget({
    super.key,
    required this.nickname,
    this.avatarUrl,
    required this.contentSnippet,
  });

  final String nickname;
  final String? avatarUrl;
  final String contentSnippet;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        AvatarWidget(url: avatarUrl, radius: 11, name: nickname),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            contentSnippet,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 11,
              height: 1.4,
            ),
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ],
    );
  }
}
