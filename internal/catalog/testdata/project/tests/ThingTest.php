<?php
use PHPUnit\Framework\Attributes\Group;

#[Group('slow')]
class ThingTest extends TestCase
{
    public function testClassic() {}

    #[Test]
    public function itUsesAttribute() {}

    #[PHPUnit\Framework\Attributes\Test]
    public function itUsesFqcnAttribute() {}

    /** @test */
    public function itUsesDocblock() {}

    public function notATest() {}

    /** just a comment */
    public function alsoNotATest() {}

    #[Group('integration')]
    public function testOne() {}

    /** @group legacy */
    public function testTwo() {}
}
