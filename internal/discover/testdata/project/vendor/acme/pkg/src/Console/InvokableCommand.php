<?php

namespace Acme\Pkg\Console;

use Symfony\Component\Console\Attribute\Argument;
use Symfony\Component\Console\Attribute\AsCommand;
use Symfony\Component\Console\Attribute\Option;

#[AsCommand(name: 'acme:invoke', description: 'Invokable')]
class InvokableCommand
{
    public function __invoke(
        #[Argument('Who to greet')] string $userName,
        #[Argument] ?string $title,
        #[Argument] array $tags = [],
        #[Option('Shout it', shortcut: 's')] bool $shout = false,
        #[Option] bool $color = true,
        #[Option('Times', 'repeat')] int $times = 1,
        #[Option] array $only = [],
    ): int {
        return 0;
    }
}
