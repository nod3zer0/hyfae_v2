import 'package:flutter/material.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import 'dm_chat_screen.dart';

class DmHomeScreen extends StatelessWidget {
  const DmHomeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final List<Map<String, String>> dms = [
      {'peer': 'alice', 'last': 'See you at the local node meetup?', 'time': '12m'},
      {'peer': 'forest_lab', 'last': 'Yes, the tincture is double extracted.', 'time': '2h'},
      {'peer': 'bob', 'last': 'Is your yggdrasil peer connection stable?', 'time': '1d'},
    ];

    return Scaffold(
      appBar: AppBar(
        title: const Text('chat'),
      ),
      body: dms.isEmpty 
        ? const Center(
            child: Text(
              'No active network connections.',
              style: TextStyle(color: HyfaeColors.textMuted),
            ),
          )
        : ListView.builder(
        itemCount: dms.length,
        itemBuilder: (context, index) {
          final dm = dms[index];
          final String initial = dm['peer']!.substring(0, 1).toUpperCase();
          
          return ListTile(
            contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            leading: AvatarWidget(
              radius: 20,
              initials: initial,
            ),
            title: Text(
              dm['peer']!,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontWeight: FontWeight.w600,
                fontSize: 14,
              ),
            ),
            subtitle: Text(
              dm['last']!,
              style: const TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 12,
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            trailing: Text(
              dm['time']!,
              style: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 11,
              ),
            ),
            onTap: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => DmChatScreen(
                    peer: dm['peer']!,
                    initial: initial,
                  ),
                ),
              );
            },
          );
        },
      ),
      floatingActionButton: FloatingActionButton(
        onPressed: () {
          ScaffoldMessenger.of(context).showSnackBar(
            const SnackBar(content: Text('Search network contacts...')),
          );
        },
        child: const Icon(Icons.add_comment),
      ),
    );
  }
}
