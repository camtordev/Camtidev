<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('customers', function (Blueprint $table) {
            $table->id();
            $table->string('name', 100);
            $table->string('email')->unique();
            $table->timestamps();
        });

        // Written by the queued job RecordCustomerActivity.
        Schema::create('activity_log', function (Blueprint $table) {
            $table->id();
            $table->foreignId('customer_id')->constrained()->cascadeOnDelete();
            $table->string('action', 40);
            $table->timestamp('created_at')->useCurrent();
        });

        // One row per run of the every-minute scheduled task (D-05).
        Schema::create('scheduled_ticks', function (Blueprint $table) {
            $table->id();
            $table->timestamp('ran_at')->useCurrent();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('scheduled_ticks');
        Schema::dropIfExists('activity_log');
        Schema::dropIfExists('customers');
    }
};
