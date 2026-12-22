# EIPC C SDK micro-benchmarks (enabled with -DEIPC_BUILD_BENCH=ON)
add_executable(bench_eipc bench_eipc.c)
target_link_libraries(bench_eipc eipc_c)

if(MSVC)
    target_compile_definitions(bench_eipc PRIVATE _CRT_SECURE_NO_WARNINGS)
endif()
