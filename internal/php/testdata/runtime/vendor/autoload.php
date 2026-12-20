<?php

namespace Illuminate\Contracts\Console {
    interface Kernel
    {
    }
}

namespace Symfony\Component\Console\Input {
    class InputArgument
    {
        public function __construct(private string $name, private bool $closure = false)
        {
        }

        public function getName(): string
        {
            return $this->name;
        }

        public function hasCompletion(): bool
        {
            return $this->closure;
        }
    }

    class InputOption extends InputArgument
    {
        public function acceptValue(): bool
        {
            return true;
        }
    }

    class InputDefinition
    {
        public function __construct(public array $arguments, public array $options)
        {
        }

        public function getArguments(): array
        {
            return $this->arguments;
        }

        public function getOptions(): array
        {
            return $this->options;
        }
    }
}

namespace Symfony\Component\Console\Completion {
    use Symfony\Component\Console\Input\InputDefinition;

    final class CompletionInput
    {
        private string $type = '';
        private string $name = '';

        private function __construct(private array $tokens, private int $current)
        {
        }

        public static function fromTokens(array $tokens, int $current): self
        {
            return new self($tokens, $current);
        }

        public function bind(InputDefinition $definition): void
        {
            $word = $this->tokens[$this->current] ?? '';
            if (str_starts_with($word, '--')) {
                $this->type = 'option';
                $this->name = substr($word, 2, -1);

                return;
            }
            $this->type = 'argument';
            $this->name = $definition->getArguments()[$this->current - 2]->getName();
        }

        public function mustSuggestArgumentValuesFor(string $name): bool
        {
            return $this->type === 'argument' && $this->name === $name;
        }

        public function mustSuggestOptionValuesFor(string $name): bool
        {
            return $this->type === 'option' && $this->name === $name;
        }

        public function getCompletionName(): string
        {
            return $this->name;
        }
    }

    final class CompletionSuggestions
    {
        private array $values = [];

        public function suggestValues(array $values): void
        {
            array_push($this->values, ...$values);
        }

        public function getValueSuggestions(): array
        {
            return $this->values;
        }
    }
}

namespace Symfony\Component\Console\Command {
    use Symfony\Component\Console\Completion\CompletionInput;
    use Symfony\Component\Console\Completion\CompletionSuggestions;
    use Symfony\Component\Console\Input\InputDefinition;

    class Command
    {
        public function __construct(private string $name, private InputDefinition $definition)
        {
        }

        public function getName(): string
        {
            return $this->name;
        }

        public function mergeApplicationDefinition(): void
        {
        }

        public function getNativeDefinition(): InputDefinition
        {
            return $this->definition;
        }

        public function getDefinition(): InputDefinition
        {
            return $this->definition;
        }

        public function complete(CompletionInput $input, CompletionSuggestions $suggestions): void
        {
        }
    }

    final class LazyCommand extends Command
    {
    }
}
